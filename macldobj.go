// macldobj.go — the linker for macOS reads an object file (GAST-153).
//
// A link for macOS is made of other things than one for Linux: Mach-O object
// files, archives as the ar of a Mac writes them (macldar.go), and libraries
// that are not linked into the program but named in it, of which the SDK has
// only a list of what they export (macldtbd.go, maclddylib.go). The linker
// for Linux (linker.go) has a model of an input that is ELF's, with its four
// kinds of section and its relocations; the one for macOS has its own, here,
// its own way from the inputs to the symbols (macldresolve.go), and its own
// way from there to a program (macldout.go).
//
// A Mach-O object file says of a relocation less than an ELF one does, and
// spreads it: the addend of a reference from code is a relocation of its own
// before the one it belongs to (ARM64_RELOC_ADDEND), the addend of a pointer
// is the number in the data, a difference of two symbols is two relocations,
// and a reference to something without a name is to a section, with the
// address in the data. The reader puts each together again into one macReloc
// that says what is referred to, so that nothing after it looks at how the
// file said it.
package main

import (
	"bytes"
	"debug/macho"
	"encoding/binary"
	"fmt"
	"os"
	"sort"
	"strings"
)

// macObject is one object file of a link for macOS.
type macObject struct {
	path     string
	archive  string // the archive that it is a member of, "" for a file
	sections []*macSection
	syms     []*macSymbol
	// subsections is MH_SUBSECTIONS_VIA_SYMBOLS: the compiler says that
	// nothing in the file reaches from one symbol's part of a section into
	// the next but through a relocation, so that a linker may move or drop
	// each part alone. clang's objects say it; gaston's do not (macho.go).
	subsections bool
	// minOS and sdk are of LC_BUILD_VERSION, 0 if the file has none (one
	// that an assembler made).
	minOS, sdk uint32
	// libraries are what the file itself asks to be linked with
	// (LC_LINKER_OPTION), as the options of a command: "-lz", or
	// "-framework" and a name.
	libraries [][]string
	// unsupported describes what the file has that the linker does not link
	// and a program may need. A link that takes the file fails with it.
	unsupported []string
}

// name is how messages name the object: the file, or "archive(member)".
func (o *macObject) name() string {
	if o.archive != "" {
		return o.archive + "(" + o.path + ")"
	}
	return o.path
}

// macSection is a section of an object file.
type macSection struct {
	obj       *macObject
	seg, name string
	flags     uint32 // the type and the attributes (S_...)
	align     uint64 // in bytes
	addr      uint64 // where the file has it; a symbol's value counts from here
	size      uint64
	data      []byte // nil for one that is zeros (S_ZEROFILL)
	relocs    []macReloc
	// Where the section is in the program (macldout.go): out is the
	// section of the program that it is part of, nil for one that is not
	// linked, and outOff where it begins there.
	out    *macOutSection
	outOff uint64
}

// The types of section that the linker tells apart, and attributes.
const (
	machoSecTypeMask       = 0xff
	machoSecLiteral4       = 0x3
	machoSecLiteral8       = 0x4
	machoSecLiteralPtrs    = 0x5
	machoSecModInit        = 0x9
	machoSecModTerm        = 0xa
	machoSecCoalesced      = 0xb
	machoSecGBZerofill     = 0xc
	machoSecLiteral16      = 0xe
	machoSecTLVRegular     = 0x11
	machoSecTLVZerofill    = 0x12
	machoSecTLVVariables   = 0x13
	machoSecTLVPointers    = 0x14
	machoSecTLVInit        = 0x15
	machoSecInitOffsets    = 0x16
	machoSecAttrDebug      = 0x02000000
	machoSecAttrLive       = 0x08000000 // S_ATTR_LIVE_SUPPORT
	machoSecAttrNoDeadStip = 0x10000000
	machoSecAttrStrip      = 0x20000000 // S_ATTR_STRIP_STATIC_SYMS
	machoSecAttrNoTOC      = 0x40000000
)

// kind is the type of the section.
func (s *macSection) kind() uint32 { return s.flags & machoSecTypeMask }

// zerofill reports whether the section has no bytes in the file.
func (s *macSection) zerofill() bool { return machoZeroType(s.flags) }

// machoZeroType reports whether a section with these flags is of a type that
// no file holds bytes of: zeroes, of the program or of each thread.
func machoZeroType(flags uint32) bool {
	k := flags & machoSecTypeMask
	return k == machoSecZerofill || k == machoSecGBZerofill || k == machoSecTLVZerofill
}

// debug reports whether the section is for a debugger only (macldwarf.go).
func (s *macSection) debug() bool {
	return s.flags&machoSecAttrDebug != 0 || s.seg == machoDwarfSegment
}

// code reports whether instructions are in the section.
func (s *macSection) code() bool { return s.flags&(machoSecPure|machoSecHasCode) != 0 }

func (s *macSection) String() string { return s.seg + "," + s.name }

// is reports whether the section is the one of that segment and name.
func (s *macSection) is(k machoSectionKind) bool { return s.seg == k.seg && s.name == k.name }

// errorf is an error of the linker about what the section has at the offset at.
func (s *macSection) errorf(at uint64, format string, args ...any) error {
	return fmt.Errorf("linker: %s: section %s, at %#x: %s", s.obj.name(), s, at, fmt.Sprintf(format, args...))
}

// macSymKind is where a symbol is.
type macSymKind uint8

const (
	macUndefined macSymKind = iota // in another file
	macDefined                     // in a section of this one
	macCommon                      // a tentative definition: a size, and no place yet
	macAbsolute                    // a number
)

// macSymbol is a symbol of an object file.
type macSymbol struct {
	obj   *macObject
	name  string
	kind  macSymKind
	sect  *macSection // of a defined one
	value uint64      // defined: from the start of its section; common: the size; absolute: the number
	align uint64      // of a common one, in bytes
	// ext is that other files see it. privateExt is that they do, and what
	// the linker writes does not show it (a hidden symbol).
	ext, privateExt bool
	weakDef         bool // a definition that another replaces
	weakRef         bool // a reference that may be to nothing
	noDeadStrip     bool // kept though nothing refers to it
	altEntry        bool // a second name inside what another symbol begins
}

// global reports whether the symbol is one of those that files share.
func (s *macSymbol) global() bool { return s.ext || s.privateExt }

// macReloc is one reference from a section to a symbol or a place.
type macReloc struct {
	offset uint64 // in the section
	kind   uint8  // machoRel...
	size   uint8  // of what is changed, in bytes
	pcrel  bool
	// What is referred to: sym, or where the file names no symbol the
	// place addend in sect. Else addend is added to sym's address.
	sym    *macSymbol
	sect   *macSection
	addend int64
	// minus is set for a difference: the value is sym + addend - minus.
	minus *macSymbol
}

// The relocations of arm64 that the writer of object files does not make.
const (
	machoRelSubtractor    = 1  // ARM64_RELOC_SUBTRACTOR
	machoRelPointerToGot  = 7  // ARM64_RELOC_POINTER_TO_GOT
	machoRelAuthenticated = 11 // ARM64_RELOC_AUTHENTICATED_POINTER
)

var machoRelNames = map[uint8]string{
	machoRelUnsigned: "UNSIGNED", machoRelSubtractor: "SUBTRACTOR", machoRelBranch26: "BRANCH26",
	machoRelPage21: "PAGE21", machoRelPageOff12: "PAGEOFF12", machoRelGotPage21: "GOT_LOAD_PAGE21",
	machoRelGotPageOff12: "GOT_LOAD_PAGEOFF12", machoRelPointerToGot: "POINTER_TO_GOT",
	machoRelTLVPage21: "TLVP_LOAD_PAGE21", machoRelTLVPageOff12: "TLVP_LOAD_PAGEOFF12",
	machoRelAddend: "ADDEND", machoRelAuthenticated: "AUTHENTICATED_POINTER",
}

// machoRelName names a relocation as Apple's headers do.
func machoRelName(kind uint8) string {
	if n, ok := machoRelNames[kind]; ok {
		return "ARM64_RELOC_" + n
	}
	return fmt.Sprintf("relocation %d", kind)
}

// Of a Mach-O file's header and symbols, what debug/macho has no names for.
const (
	machoSubsectionsViaSymbols = 0x2000 // MH_SUBSECTIONS_VIA_SYMBOLS
	machoCPUSubtypeMask        = 0x00ffffff
	machoCPUSubtypeArm64e      = 2
	machoLCLinkerOption        = 0x2d
	machoLCVersionMinMacOS     = 0x24
	machoNStab                 = 0xe0 // n_type: an entry for a debugger
	machoNTypeMask             = 0x0e
	machoNIndr                 = 0xa
	machoNoDeadStrip           = 0x20 // n_desc
	machoAltEntry              = 0x200
	machoSymbolResolver        = 0x100
)

// macPlatformNames are the systems that a Mach-O file can be for.
var macPlatformNames = map[uint32]string{
	1: "macOS", 2: "iOS", 3: "tvOS", 4: "watchOS", 5: "bridgeOS", 6: "Mac Catalyst",
	7: "the iOS simulator", 8: "the tvOS simulator", 9: "the watchOS simulator", 10: "DriverKit",
	11: "visionOS", 12: "the visionOS simulator",
}

// loadMacObject reads the object file at path.
func loadMacObject(path string) (*macObject, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("linker: %w", err)
	}
	return parseMacObject(path, "", data)
}

// notMachO says what a file is that is no Mach-O file for arm64, "" if it
// is one. The files that reach a link for macOS by mistake are of few kinds,
// and each has a reason that the message can give.
func notMachO(data []byte) string {
	if len(data) < 4 {
		return "is not an object file"
	}
	switch magic := binary.LittleEndian.Uint32(data); {
	case magic == machoMagic64:
		return ""
	case bytes.HasPrefix(data, []byte("\x7fELF")):
		return "is an ELF file, which is of Linux: compile it with --target=" + macosTargetName
	case magic == 0x0b17c0de || bytes.HasPrefix(data, []byte("BC\xc0\xde")):
		return "is LLVM bitcode (of -flto), which gaston does not link"
	case magic == 0xfeedface:
		return "is a Mach-O file for 32 bits"
	}
	return "is not a Mach-O object file"
}

// parseMacObject reads an object file from its bytes. archive is the archive
// that it is a member of, "" if it is a file.
func parseMacObject(path, archive string, data []byte) (*macObject, error) {
	obj := &macObject{path: path, archive: archive}
	fail := func(format string, args ...any) (*macObject, error) {
		return nil, fmt.Errorf("linker: %s: %s", obj.name(), fmt.Sprintf(format, args...))
	}
	data, err := machoSlice(data)
	if err != nil {
		return fail("%v", err)
	}
	if why := notMachO(data); why != "" {
		return fail("%s", why)
	}
	f, err := macho.NewFile(bytes.NewReader(data))
	if err != nil {
		return fail("%v", err)
	}
	defer f.Close()
	switch {
	case uint32(f.Cpu) != machoCPUArm64:
		return fail("is for %v, not for arm64", f.Cpu)
	case f.SubCpu&machoCPUSubtypeMask == machoCPUSubtypeArm64e:
		return fail("is for arm64e, whose pointers are signed: gaston links arm64")
	case f.Type != macho.TypeObj:
		return fail("is not an object file (its type is %v)", f.Type)
	}
	obj.subsections = uint32(f.Flags)&machoSubsectionsViaSymbols != 0
	if err := obj.loadCommands(f); err != nil {
		return fail("%v", err)
	}

	for _, s := range f.Sections {
		sec := &macSection{obj: obj, seg: s.Seg, name: s.Name, flags: s.Flags, addr: s.Addr, size: s.Size}
		if s.Align > 15 {
			return fail("section %s is aligned to 2^%d bytes", sec, s.Align)
		}
		sec.align = 1 << s.Align
		if s.Size > maxObjectSize {
			return fail("section %s is of %d bytes", sec, s.Size)
		}
		if !sec.zerofill() {
			if uint64(s.Offset)+s.Size > uint64(len(data)) {
				return fail("section %s ends after the file does", sec)
			}
			sec.data = data[s.Offset : uint64(s.Offset)+s.Size]
		}
		obj.sections = append(obj.sections, sec)
	}
	syms, err := machoSymtab(f, data)
	if err != nil {
		return fail("%v", err)
	}
	if err := obj.readSymbols(syms); err != nil {
		return fail("%v", err)
	}
	for i, s := range f.Sections {
		if err := obj.readRelocs(obj.sections[i], s.Relocs); err != nil {
			return fail("section %s: %v", obj.sections[i], err)
		}
	}
	return obj, nil
}

// machoSystems says which systems the load commands of an object file or a
// library name: whether macOS is one, and another one if there is any. A file
// may be for several at once, with a command for each: Apple's own are for
// macOS and for Mac Catalyst. One that names none is taken as it comes; one
// that names some, and macOS not among them, is not for macOS.
func machoSystems(f *macho.File) (forMacOS bool, another string) {
	for _, l := range f.Loads {
		raw := l.Raw()
		if len(raw) < 12 {
			continue
		}
		switch binary.LittleEndian.Uint32(raw) {
		case machoLCVersionMinMacOS:
			forMacOS = true
		case machoLCBuildVersion:
			platform := binary.LittleEndian.Uint32(raw[8:])
			if platform == machoPlatformMacOS {
				forMacOS = true
			} else if another = macPlatformNames[platform]; another == "" {
				another = fmt.Sprintf("platform %d", platform)
			}
		}
	}
	return forMacOS, another
}

// loadCommands reads from the load commands what the header of sections and
// the symbol table do not say.
func (obj *macObject) loadCommands(f *macho.File) error {
	if forMacOS, another := machoSystems(f); another != "" && !forMacOS {
		return fmt.Errorf("was compiled for %s, not for macOS", another)
	}
	for _, l := range f.Loads {
		raw := l.Raw()
		if len(raw) < 8 {
			continue
		}
		switch binary.LittleEndian.Uint32(raw) {
		case machoLCBuildVersion:
			if len(raw) < 24 {
				return fmt.Errorf("LC_BUILD_VERSION is cut short")
			}
			if binary.LittleEndian.Uint32(raw[8:]) == machoPlatformMacOS {
				obj.minOS, obj.sdk = binary.LittleEndian.Uint32(raw[12:]), binary.LittleEndian.Uint32(raw[16:])
			}
		case machoLCVersionMinMacOS:
			if len(raw) >= 16 {
				obj.minOS, obj.sdk = binary.LittleEndian.Uint32(raw[8:]), binary.LittleEndian.Uint32(raw[12:])
			}
		case machoLCLinkerOption:
			if len(raw) < 12 {
				return fmt.Errorf("LC_LINKER_OPTION is cut short")
			}
			count := binary.LittleEndian.Uint32(raw[8:])
			words := strings.Split(strings.TrimRight(string(raw[12:]), "\x00"), "\x00")
			if uint64(count) > uint64(len(words)) {
				return fmt.Errorf("LC_LINKER_OPTION has %d words and says %d", len(words), count)
			}
			obj.libraries = append(obj.libraries, words[:count])
		}
	}
	return nil
}

// machoSymtab reads the symbol table of a Mach-O file. debug/macho reads it
// too, and takes the first "_" from each name that has a dot in it, which is
// right for the symbols of Go and wrong for "_main.count" of C.
func machoSymtab(f *macho.File, data []byte) ([]macho.Symbol, error) {
	for _, l := range f.Loads {
		raw := l.Raw()
		if len(raw) < 24 || binary.LittleEndian.Uint32(raw) != machoLCSymtab {
			continue
		}
		symoff, nsyms := uint64(binary.LittleEndian.Uint32(raw[8:])), uint64(binary.LittleEndian.Uint32(raw[12:]))
		stroff, strsize := uint64(binary.LittleEndian.Uint32(raw[16:])), uint64(binary.LittleEndian.Uint32(raw[20:]))
		if symoff+nsyms*machoNlistLen > uint64(len(data)) || stroff+strsize > uint64(len(data)) {
			return nil, fmt.Errorf("the symbol table ends after the file does")
		}
		strs := data[stroff : stroff+strsize]
		syms := make([]macho.Symbol, nsyms)
		for i := range syms {
			n := data[symoff+uint64(i)*machoNlistLen:]
			strx := uint64(binary.LittleEndian.Uint32(n))
			if strx >= strsize && strx != 0 {
				return nil, fmt.Errorf("the name of symbol %d is outside the table of names", i)
			}
			name := ""
			if strx < strsize {
				end := bytes.IndexByte(strs[strx:], 0)
				if end < 0 {
					end = len(strs[strx:])
				}
				name = string(strs[strx : strx+uint64(end)])
			}
			syms[i] = macho.Symbol{Name: name, Type: n[4], Sect: n[5],
				Desc: binary.LittleEndian.Uint16(n[6:]), Value: binary.LittleEndian.Uint64(n[8:])}
		}
		return syms, nil
	}
	return nil, nil
}

// readSymbols makes the symbols of the object from the entries of its symbol
// table, one for one, so that a relocation's number of a symbol is an index.
func (obj *macObject) readSymbols(syms []macho.Symbol) error {
	for _, s := range syms {
		sym := &macSymbol{obj: obj, name: s.Name}
		obj.syms = append(obj.syms, sym)
		if s.Type&machoNStab != 0 {
			// For a debugger: no symbol of the program. It keeps its
			// place in the list and is not referred to.
			sym.name, sym.kind = "", macAbsolute
			continue
		}
		sym.ext = s.Type&machoNExt != 0
		if s.Type&machoNPExt != 0 {
			sym.ext, sym.privateExt = false, true
		}
		sym.weakRef = s.Desc&machoWeakRef != 0
		sym.noDeadStrip = s.Desc&machoNoDeadStrip != 0
		switch s.Type & machoNTypeMask {
		case machoNUndf:
			if s.Value != 0 {
				// A tentative definition: "int x;" with -fcommon. The
				// value is its size, and its alignment is in n_desc.
				sym.kind, sym.value, sym.align = macCommon, s.Value, 1<<(s.Desc>>8&0xf)
				sym.weakRef = false
			}
		case machoNAbs:
			sym.kind, sym.value = macAbsolute, s.Value
		case machoNSect:
			if s.Sect == 0 || int(s.Sect) > len(obj.sections) {
				return fmt.Errorf("symbol %q is in section %d of %d", s.Name, s.Sect, len(obj.sections))
			}
			sec := obj.sections[s.Sect-1]
			if s.Value < sec.addr || s.Value > sec.addr+sec.size {
				return fmt.Errorf("symbol %q is at %#x, outside its section %s", s.Name, s.Value, sec)
			}
			sym.kind, sym.sect, sym.value = macDefined, sec, s.Value-sec.addr
			sym.weakDef = s.Desc&machoWeakDef != 0
			sym.altEntry = s.Desc&machoAltEntry != 0
			sym.weakRef = false
			if s.Desc&machoSymbolResolver != 0 {
				obj.unsupported = append(obj.unsupported, fmt.Sprintf("the symbol resolver %s", s.Name))
			}
		case machoNIndr:
			obj.unsupported = append(obj.unsupported, fmt.Sprintf("the indirect symbol %s", s.Name))
		default:
			return fmt.Errorf("symbol %q is of type %#x", s.Name, s.Type)
		}
	}
	return nil
}

// sectionAt is the section that has the address addr of the file. An address
// at the end of a section is of the next one where that begins there, as the
// address of a symbol would be.
func (obj *macObject) sectionAt(addr uint64) *macSection {
	var end *macSection
	for _, s := range obj.sections {
		switch {
		case addr >= s.addr && addr < s.addr+s.size:
			return s
		case addr == s.addr+s.size && end == nil:
			end = s
		}
	}
	return end
}

// readRelocs makes the references of a section from its relocations.
func (obj *macObject) readRelocs(sec *macSection, relocs []macho.Reloc) error {
	if len(relocs) > 0 && sec.zerofill() {
		return fmt.Errorf("it is of zeros and has relocations")
	}
	// What the relocation before said of the next one.
	var addend int64
	var hasAddend bool
	var minus *macSymbol
	for _, r := range relocs {
		if r.Scattered {
			return fmt.Errorf("a scattered relocation, which arm64 does not have")
		}
		kind := r.Type
		where := fmt.Sprintf("%s at %#x", machoRelName(kind), r.Addr)
		symbol := func() (*macSymbol, error) {
			if !r.Extern {
				return nil, fmt.Errorf("%s names no symbol", where)
			}
			if int(r.Value) >= len(obj.syms) {
				return nil, fmt.Errorf("%s is to symbol %d of %d", where, r.Value, len(obj.syms))
			}
			if s := obj.syms[r.Value]; s.name != "" || s.kind != macAbsolute {
				return s, nil
			}
			return nil, fmt.Errorf("%s is to an entry of the symbol table that is for a debugger", where)
		}
		if kind == machoRelAddend {
			if hasAddend || minus != nil {
				return fmt.Errorf("%s follows a relocation that is not complete", where)
			}
			// 24 bits with a sign, where the number of a symbol is.
			addend, hasAddend = int64(int32(r.Value<<8))>>8, true
			continue
		}
		if kind == machoRelSubtractor {
			if hasAddend || minus != nil {
				return fmt.Errorf("%s follows a relocation that is not complete", where)
			}
			s, err := symbol()
			if err != nil {
				return err
			}
			minus = s
			continue
		}

		rel := macReloc{offset: uint64(r.Addr), kind: kind, size: 1 << r.Len, pcrel: r.Pcrel, minus: minus}
		if rel.offset+uint64(rel.size) > sec.size {
			return fmt.Errorf("%s is outside the section", where)
		}
		at := sec.data[rel.offset:]
		// What kind of thing each relocation changes, and how the file
		// says the addend.
		switch kind {
		case machoRelUnsigned:
			if rel.size != 4 && rel.size != 8 || rel.pcrel || hasAddend {
				return fmt.Errorf("%s: of %d bytes, pcrel %v", where, rel.size, rel.pcrel)
			}
			if rel.size == 8 {
				rel.addend = int64(binary.LittleEndian.Uint64(at))
			} else {
				rel.addend = int64(int32(binary.LittleEndian.Uint32(at)))
			}
		case machoRelBranch26, machoRelPage21, machoRelGotPage21, machoRelTLVPage21:
			if rel.size != 4 || !rel.pcrel {
				return fmt.Errorf("%s: of %d bytes, pcrel %v", where, rel.size, rel.pcrel)
			}
			rel.addend = addend
		case machoRelPageOff12, machoRelGotPageOff12, machoRelTLVPageOff12:
			if rel.size != 4 || rel.pcrel {
				return fmt.Errorf("%s: of %d bytes, pcrel %v", where, rel.size, rel.pcrel)
			}
			rel.addend = addend
		case machoRelPointerToGot:
			if rel.size != 4 && rel.size != 8 || rel.pcrel != (rel.size == 4) || hasAddend {
				return fmt.Errorf("%s: of %d bytes, pcrel %v", where, rel.size, rel.pcrel)
			}
		case machoRelAuthenticated:
			return fmt.Errorf("%s is of arm64e, whose pointers are signed", where)
		default:
			return fmt.Errorf("%s is not a relocation of arm64", where)
		}
		if minus != nil && kind != machoRelUnsigned {
			return fmt.Errorf("%s follows ARM64_RELOC_SUBTRACTOR, which is for a difference in data", where)
		}
		if hasAddend && (kind == machoRelGotPage21 || kind == machoRelGotPageOff12 || kind == machoRelTLVPage21 || kind == machoRelTLVPageOff12) {
			return fmt.Errorf("%s has an addend, and is to an entry of a table", where)
		}

		if r.Extern {
			s, err := symbol()
			if err != nil {
				return err
			}
			rel.sym = s
		} else {
			// To a place that has no name: the section by its number,
			// and in the data the address in the file. Compilers write
			// this for pointers only (in what a debugger and the
			// unwinder read).
			if kind != machoRelUnsigned || minus != nil {
				return fmt.Errorf("%s names no symbol", where)
			}
			if r.Value == 0 || int(r.Value) > len(obj.sections) {
				return fmt.Errorf("%s is to section %d of %d", where, r.Value, len(obj.sections))
			}
			target := obj.sections[r.Value-1]
			addr := uint64(rel.addend)
			if addr < target.addr || addr > target.addr+target.size {
				return fmt.Errorf("%s is to %#x, outside section %s", where, addr, target)
			}
			rel.sect, rel.addend = target, int64(addr-target.addr)
		}
		sec.relocs = append(sec.relocs, rel)
		addend, hasAddend, minus = 0, false, nil
	}
	if hasAddend || minus != nil {
		return fmt.Errorf("the last relocation is not complete")
	}
	// The file has them from the end of the section to its start.
	sort.SliceStable(sec.relocs, func(i, j int) bool { return sec.relocs[i].offset < sec.relocs[j].offset })
	return nil
}
