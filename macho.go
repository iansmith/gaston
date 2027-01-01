package main

import (
	"bytes"
	"cmp"
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
	"slices"
	"strconv"
	"strings"
)

// macho.go: object files for macOS (GAST-149).
//
// The object writer (objgen.go) lays a file out once: which bytes are in which
// section, where each symbol is, which instruction or word needs an address
// and whose. It says so in the terms of ELF, which is what it writes for
// Linux. For macOS this file says the same in the terms of Mach-O: it reads
// what the object writer made and writes it again, with other sections, other
// names and other relocations. Nothing is laid out here a second time, so the
// two kinds of object file cannot come to disagree about the code.
//
// What differs:
//
//   - Sections. .text is __TEXT,__text; .rodata is __TEXT,__const, after the
//     string literals that a linker for macOS merges, which are
//     __TEXT,__cstring; .data is __DATA,__data and .bss __DATA,__bss; the
//     constants that hold addresses, which position independent code keeps
//     apart (.data.rel.ro), are __DATA,__const.
//   - Symbols. A C name has "_" before it, and a label of the compiler's own,
//     as .str3, "l_": such a symbol is the linker's to use and is in no
//     program. A hidden symbol is "private external". The symbols are in three
//     groups, which LC_DYSYMTAB counts: local, defined and undefined.
//   - Relocations. One names a symbol and never a section, and has no addend
//     of its own: the addend of an address in data is in the data, and that of
//     an instruction in a relocation before it (ARM64_RELOC_ADDEND).
//
// The file is one segment without a name, as every object file of macOS is. It
// does not say that its sections may be cut at their symbols
// (MH_SUBSECTIONS_VIA_SYMBOLS): the code refers to labels in other functions,
// and to its symbols with a distance, which holds only while a section stays
// in one piece.
//
// Apple's linker (ld-1167.5) counts a weak definition twice when another file
// replaces it and the definition is the first thing of its section in a file
// that does not say that. A label at the same address is not enough: the
// definition must occupy a place other than offset 0. When a weak definition
// would begin a section, the writer puts padding before it so that the first
// contents stay as aligned as they were at offset 0: at least 4 bytes for
// code, at least 8 for other sections, then a multiple of the section's
// alignment (GAST-185). A file that says .subsections_via_symbols needs
// none of this. The descriptors of thread-local variables are made after
// that first padding, so a weak descriptor that would begin
// __DATA,__thread_vars is padded too. Apple's linker requires that
// section to be a multiple of 24 bytes, so the pad is one unused
// descriptor: the bootstrap of the system, and a byte of its own in
// __thread_bss.

// Numbers of the Mach-O format (<mach-o/loader.h>, <mach-o/nlist.h>,
// <mach-o/arm64/reloc.h>).
const (
	machoMagic64    = 0xfeedfacf
	machoCPUArm64   = 0x0100000c
	machoTypeObject = 1 // MH_OBJECT

	machoLCSymtab       = 0x2
	machoLCDysymtab     = 0xb
	machoLCSegment64    = 0x19
	machoLCBuildVersion = 0x32
	machoLCLinkerHint   = 0x2e // LC_LINKER_OPTIMIZATION_HINT

	machoPlatformMacOS = 1

	machoSecRegular  = 0x0
	machoSecZerofill = 0x1
	machoSecCStrings = 0x2
	machoSecCode     = 0x80000400 // S_ATTR_PURE_INSTRUCTIONS | S_ATTR_SOME_INSTRUCTIONS
	machoSecHasCode  = 0x400      // S_ATTR_SOME_INSTRUCTIONS
	machoSecPure     = 0x80000000 // S_ATTR_PURE_INSTRUCTIONS

	machoSecLazyPointers = 0x7
	machoSecInterposing  = 0xd
	machoSecNameLen      = 16 // of the name of a segment or a section

	// Thread-local variables.
	machoThreadVarLen = 24                // a descriptor: the function, the key, the place
	machoThreadBoot   = "__tlv_bootstrap" // the function of the system that a descriptor names first
	machoThreadInit   = "$tlv$init"       // after the name of a variable: its place in what is copied

	machoNUndf    = 0x0
	machoNExt     = 0x1
	machoNAbs     = 0x2
	machoNSect    = 0xe
	machoNPExt    = 0x10
	machoWeakRef  = 0x40 // n_desc
	machoWeakDef  = 0x80
	machoNlistLen = 16
	machoRelocLen = 8

	machoRelUnsigned      = 0  // ARM64_RELOC_UNSIGNED
	machoRelBranch26      = 2  // ARM64_RELOC_BRANCH26
	machoRelPage21        = 3  // ARM64_RELOC_PAGE21
	machoRelPageOff12     = 4  // ARM64_RELOC_PAGEOFF12
	machoRelGotPage21     = 5  // ARM64_RELOC_GOT_LOAD_PAGE21
	machoRelGotPageOff12  = 6  // ARM64_RELOC_GOT_LOAD_PAGEOFF12
	machoRelTLVPage21     = 8  // ARM64_RELOC_TLVP_LOAD_PAGE21
	machoRelTLVPageOff12  = 9  // ARM64_RELOC_TLVP_LOAD_PAGEOFF12
	machoRelAddend        = 10 // ARM64_RELOC_ADDEND
	machoAddendBits       = 24
	machoPrivatePrefix    = "l_"
	machoCStringEndSymbol = ".cstrings.end" // in .rodata: where the string literals of __cstring end
)

// machoSection is a section of the object file.
type machoSection struct {
	machoSectionKind
	align    int    // in bytes, a power of two
	data     []byte // nil if the section is zeroes that the file does not hold
	size     uint64
	relocs   []machoReloc
	addr     uint64
	indirect uint32 // where its entries of the indirect symbols begin
}

// machoSectionKind is what a section of Mach-O is said to be: its segment and
// its name, its type and attributes, and the size of a stub if it is of
// stubs. The assembler has the same of each of its sections (asmmacho.go).
type machoSectionKind struct {
	seg, name string
	flags     uint32
	stub      uint32
}

func (k machoSectionKind) String() string { return k.seg + "," + k.name }

// machoStandard is the section of that name with the type and attributes that
// it has without a program saying them (machoStandardSections).
func machoStandard(seg, name string) machoSectionKind {
	return machoSectionKind{seg: seg, name: name, flags: machoStandardSections[seg+","+name]}
}

// machoWriterSections are the three sections that the object writer has
// itself, as Mach-O names them.
var machoWriterSections = map[string][2]string{".text": {"__TEXT", "__text"}, ".data": {"__DATA", "__data"}, ".bss": {"__DATA", "__bss"}}

// machoReloc is one entry of the relocations of a section.
type machoReloc struct {
	addr   uint32 // from the start of the section
	sym    *machoSym
	addend int32 // of ARM64_RELOC_ADDEND, which names no symbol
	pcrel  bool
	length uint8 // the size is 1 << length bytes
	typ    uint8
	// to and at are of a relocation that names a section and no symbol: the
	// word holds the address of the byte at of the section to, which is
	// known when the sections have their addresses.
	to *machoSection
	at uint64
}

// machoSym is a symbol of the object file.
type machoSym struct {
	name  string
	typ   uint8
	sect  *machoSection // nil if it is in none
	desc  uint16
	value uint64 // from the start of its section; the size of a common symbol
	index int    // in the symbol table
	group int    // 0 local, 1 defined, 2 undefined
	used  bool   // a relocation names it
}

// machoPart is a piece of an ELF section and where it is in a section of
// Mach-O. Of .rodata the string literals are one piece and the rest another;
// the other way round, a section of Mach-O holds the pieces of every ELF
// section that is one to macOS: the constructors of all priorities, or what
// the program put into "__DATA,__mine" spelled in two ways.
type machoPart struct {
	from, to uint64 // in the ELF section
	sec      *machoSection
	base     uint64 // where from is in sec
}

// verbatimSymbol is before the name of a symbol that an asm label gave: it is
// the name in the object file as it stands, where a C name has the prefix of
// the system before it. The headers of macOS write the "_" themselves:
// fopen is declared with __asm("_fopen").
const verbatimSymbol = "\x01"

// nameOfSymbol is the name that the symbol sym of an object file has for the
// object writer: what machoName makes sym of. The symbol of a C name is that
// name, so that a function is the same one by its name and by an asm label
// that spells its symbol ("_memcpy" is memcpy); any other symbol is itself,
// marked.
func nameOfSymbol(sym string) string {
	name, ok := strings.CutPrefix(sym, targetSystem.symbolPrefix)
	if !ok || name == "" || machoName(name) != sym {
		return verbatimSymbol + sym
	}
	return name
}

// machoName is the name that a symbol of the object writer has in Mach-O.
func machoName(name string) string {
	switch {
	case strings.HasPrefix(name, verbatimSymbol):
		return name[len(verbatimSymbol):]
	case strings.HasPrefix(name, "."):
		return machoPrivatePrefix + name // the compiler's own: .str3
	}
	return targetSystem.symbolPrefix + name
}

// symbolName is the name that the symbol of a function or an object has in the
// object file.
func symbolName(name string) string {
	if targetSystem.format == formatMachO {
		return machoName(name)
	}
	return name
}

// machoSectionOf says which section of Mach-O the ELF section s is. ok is
// false for a section that says something to a linker of ELF only.
func machoSectionOf(s *elf.Section) (sec *machoSection, ok bool, err error) {
	align := int(max(s.Addralign, 1))
	is := func(seg, name string, flags uint32) (*machoSection, bool, error) {
		return &machoSection{machoSectionKind: machoSectionKind{seg: seg, name: name, flags: flags}, align: align}, true, nil
	}
	own, isOwn := machoWriterSections[s.Name]
	switch {
	case s.Type == elf.SHT_NULL, s.Type == elf.SHT_SYMTAB, s.Type == elf.SHT_STRTAB, s.Type == elf.SHT_RELA,
		s.Name == ".note.GNU-stack":
		return nil, false, nil
	case s.Flags&elf.SHF_TLS != 0 && s.Type == elf.SHT_NOBITS:
		return is("__DATA", "__thread_bss", machoSecTLVZerofill)
	case s.Flags&elf.SHF_TLS != 0:
		return is("__DATA", "__thread_data", machoSecTLVRegular)
	case isOwn:
		// Its instructions are in the first of the three.
		flags := machoStandard(own[0], own[1]).flags
		if s.Flags&elf.SHF_EXECINSTR != 0 {
			flags |= machoSecHasCode
		}
		return is(own[0], own[1], flags)
	case s.Name == stdRodata:
		return is("__TEXT", "__const", 0)
	case s.Name == relroSection:
		return is("__DATA", "__const", 0)
	case s.Type == elf.SHT_INIT_ARRAY:
		// The constructors (initfini.go), and the functions that register
		// the destructors: macOS has one section for them all, which
		// machoFromELF fills in the order of their priorities.
		return is("__DATA", "__mod_init_func", machoSecModInit)
	case strings.Contains(s.Name, ","):
		// The program's own (the section attribute).
		if sec, err = machoSectionNamed(s.Name); err != nil {
			return nil, false, fmt.Errorf("section '%s': %w", s.Name, err)
		}
		if sec.align = align; s.Flags&elf.SHF_EXECINSTR != 0 {
			sec.flags |= machoSecHasCode
		}
		return sec, true, nil
	}
	for sec, name := range dwarfSecNames {
		if sec > 0 && s.Flags&elf.SHF_ALLOC == 0 && s.Name == dwarfSec(sec).elfName() {
			return is(machoDwarfSegment, name, machoSecAttrDebug)
		}
	}
	return nil, false, fmt.Errorf("section '%s' has no place in an object file for macOS: a section there is named by its segment "+
		"and its own name, as __DATA,__mine", s.Name)
}

// The types and the attributes of a section as they are written after its
// name (LLVM's MCSectionMachO; the names are those of Apple's assembler).
var (
	machoSectionTypes = map[string]uint32{
		"regular": machoSecRegular, "zerofill": machoSecZerofill, "cstring_literals": machoSecCStrings,
		"4byte_literals": machoSecLiteral4, "8byte_literals": machoSecLiteral8, "literal_pointers": machoSecLiteralPtrs,
		"non_lazy_symbol_pointers": machoSecNonLazyPointers, "lazy_symbol_pointers": machoSecLazyPointers, "symbol_stubs": machoSecSymbolStubs,
		"mod_init_funcs": machoSecModInit, "mod_term_funcs": machoSecModTerm, "coalesced": machoSecCoalesced,
		"interposing": machoSecInterposing, "16byte_literals": machoSecLiteral16, "thread_local_regular": machoSecTLVRegular,
		"thread_local_zerofill": machoSecTLVZerofill, "thread_local_variables": machoSecTLVVariables,
		"thread_local_variable_pointers": machoSecTLVPointers, "thread_local_init_function_pointers": machoSecTLVInit,
	}
	// machoStandardSections are the sections that have a type or attributes
	// without the program writing them: the ones that a compiler for macOS
	// makes itself, which clang has before it reads the first name. A
	// constructor that the program lists by hand in __DATA,__mod_init_func is
	// one that the system runs.
	machoStandardSections = map[string]uint32{
		"__TEXT,__text": machoSecPure, "__TEXT,__cstring": machoSecCStrings, "__TEXT,__literal4": machoSecLiteral4,
		"__TEXT,__literal8": machoSecLiteral8, "__TEXT,__literal16": machoSecLiteral16,
		"__TEXT,__textcoal_nt": machoSecPure | machoSecCoalesced, "__TEXT,__const_coal": machoSecCoalesced,
		"__DATA,__datacoal_nt": machoSecCoalesced, "__DATA,__common": machoSecZerofill, "__DATA,__bss": machoSecZerofill,
		"__DATA,__mod_init_func": machoSecModInit, "__DATA,__mod_term_func": machoSecModTerm,
		"__DATA,__thread_data": machoSecTLVRegular, "__DATA,__thread_bss": machoSecTLVZerofill,
		"__DATA,__thread_vars": machoSecTLVVariables, "__DATA,__thread_init": machoSecTLVInit,
		"__DATA,__thread_ptr": machoSecTLVPointers, "__DATA,__la_symbol_ptr": machoSecLazyPointers,
		"__DATA,__nl_symbol_ptr": machoSecNonLazyPointers,
	}
	machoSectionAttrs = map[string]uint32{
		"pure_instructions": machoSecPure, "no_toc": machoSecAttrNoTOC, "strip_static_syms": machoSecAttrStrip,
		"no_dead_strip": machoSecAttrNoDeadStip, "live_support": machoSecAttrLive, "self_modifying_code": 0x04000000,
		"debug": machoSecAttrDebug,
	}
)

// machoSectionNamed reads the name that a C program gives a section of macOS
// (machoSectionSpec). A section of a type that holds no bytes of the file, or
// that the linker fills itself, is not one that gaston puts a program's
// objects in; assembly may write into any.
func machoSectionNamed(spec string) (*machoSection, error) {
	sec, err := machoSectionSpec(spec)
	if err != nil {
		return nil, err
	}
	return sec, machoOwnSection(sec)
}

// machoSectionSpec reads the name of a section of macOS as a program writes
// it:
//
//	segment,section[,type[,attribute+attribute[,size of a stub]]]
//
// as "__DATA,__mine" or "__TEXT,__fast,regular,pure_instructions". What clang
// refuses is refused here in its words, and what it takes is taken as it
// takes it: a segment that is too long is cut, and attributes without a type
// before them say nothing.
func machoSectionSpec(spec string) (*machoSection, error) {
	var f [5]string
	for i, part := range strings.Split(spec, ",") {
		if i < len(f) {
			f[i] = strings.TrimSpace(part)
		}
	}
	seg, name, typ, attrs, stub := f[0], f[1], f[2], f[3], f[4]
	const says = "mach-o section specifier "
	switch {
	case name == "":
		return nil, errors.New(says + "requires a segment and section separated by a comma")
	case len(name) > machoSecNameLen:
		return nil, fmt.Errorf(says+"requires a section whose length is between 1 and %d characters", machoSecNameLen)
	}
	sec := &machoSection{machoSectionKind: machoStandard(seg[:min(len(seg), machoSecNameLen)], name)}
	if typ == "" {
		// Nothing after the name counts then. One of the system's own
		// sections is of its type all the same.
		return sec, nil
	}
	kind, ok := machoSectionTypes[typ]
	if !ok {
		return nil, errors.New(says + "uses an unknown section type")
	}
	if sec.flags = kind; attrs == "" {
		stub = "" // clang looks at it behind attributes only
	}
	for _, a := range strings.Split(attrs, "+") {
		bit, ok := machoSectionAttrs[strings.TrimSpace(a)]
		if a != "" && !ok {
			return nil, errors.New(says + "has invalid attribute")
		}
		sec.flags |= bit
	}
	switch {
	case stub == "" && sec.flags == machoSecSymbolStubs: // LLVM asks only where no attribute is
		return nil, errors.New(says + "of type 'symbol_stubs' requires a size specifier")
	case stub != "" && kind != machoSecSymbolStubs:
		return nil, errors.New(says + "cannot have a stub size specified because it does not have type 'symbol_stubs'")
	case stub != "":
		n, err := strconv.ParseUint(stub, 0, 32)
		if err != nil {
			return nil, errors.New(says + "has a malformed stub size")
		}
		sec.stub = uint32(n)
	}
	return sec, nil
}

// machoOwnSection is an error for a section of a type that gaston puts
// nothing of a program into: the ones that a linker fills, and those of
// thread-local variables, which have their descriptors made for them
// (machoThreadVars).
func machoOwnSection(sec *machoSection) error {
	switch kind := sec.flags & machoSecTypeMask; kind {
	case machoSecNonLazyPointers, machoSecLazyPointers, machoSecSymbolStubs,
		machoSecTLVRegular, machoSecTLVZerofill, machoSecTLVVariables, machoSecTLVPointers, machoSecTLVInit:
		for name, k := range machoSectionTypes {
			if k == kind {
				return fmt.Errorf("gaston puts nothing of a program into %s,%s, a section of the type '%s'", sec.seg, sec.name, name)
			}
		}
	}
	return nil
}

// machoNotes is what assembly says of an object file for macOS that the object
// writer has no way to say (asmmacho.go): it lays the file out in the terms of
// ELF, and these are the terms of Mach-O.
type machoNotes struct {
	// file: the object is that of a file of assembly, and not of a C file
	// with assembly in it. Its sections are then the ones of sections, in
	// that order, whether or not something is in them, and no others.
	file bool
	// sections are the sections that the assembly names, in the order they
	// began, with the name each has in what the object writer made.
	sections []machoNoteSection
	// symbols has the symbols that a directive says more of, by the names
	// of the object writer.
	symbols map[string]machoNoteSymbol
	// subsections: the file says that its sections may be cut at their
	// symbols (.subsections_via_symbols).
	subsections bool
	// build is the system that the file says it is for (.build_version),
	// nil if it says none: then it is the one of the command.
	build *machoBuild
	// indirect are the entries of the indirect symbols, in their order.
	indirect []machoIndirect
	// options are what the file asks the linker for (.linker_option).
	options [][]string
	// regions are the data among the instructions (.data_region), and hints
	// the groups of instructions that a linker may shorten (.loh).
	regions []machoRegion
	hints   []machoHint
	// frames are the frames of the functions of the C code, by the names
	// of the object writer, for the unwinder (machounwind.go).
	frames map[string]frameSteps
}

// machoPlace is a place in a section, which has the name that the object
// writer gave it.
type machoPlace struct {
	section string
	off     uint64
}

// machoRegion is an entry of LC_DATA_IN_CODE.
type machoRegion struct {
	at     machoPlace
	length uint64
	kind   uint16
}

// machoHint is an entry of LC_LINKER_OPTIMIZATION_HINT: the kind of the
// group and where its instructions are.
type machoHint struct {
	kind uint64
	at   []machoPlace
}

type machoNoteSection struct {
	elf string // the name in what the object writer made
	machoSectionKind
}

type machoNoteSymbol struct {
	desc   uint16 // n_desc
	listed bool   // it is in the table of symbols though nothing refers to it
}

// machoBuild is LC_BUILD_VERSION: the oldest system and the SDK.
type machoBuild struct{ minOS, sdk osVersion }

// machoIndirect is an entry of the indirect symbols: the section of pointers
// or stubs that it is for, and the symbol.
type machoIndirect struct{ section, symbol string }

// machoFromELF writes the object file obj, which the object writer made for
// the target of macOS, as Mach-O.
// attrs has what the program says of its symbols that ELF has no way to say:
// which of them a linker is to leave in though nothing refers to them. notes
// is the same of what assembly says, nil if the file has none.
func machoFromELF(obj []byte, attrs map[string]*SymbolAttrs, notes *machoNotes) ([]byte, error) {
	if notes == nil {
		notes = &machoNotes{}
	}
	f, err := elf.NewFile(bytes.NewReader(obj))
	if err != nil {
		return nil, fmt.Errorf("the object file for macOS: %w", err)
	}
	elfSyms, err := f.Symbols()
	if err != nil && err != elf.ErrNoSymbols {
		return nil, fmt.Errorf("the object file for macOS: %w", err)
	}

	// Where the string literals end in .rodata.
	cstringEnd := uint64(0)
	for _, s := range elfSyms {
		if s.Name == machoCStringEndSymbol {
			cstringEnd = s.Value
		}
	}

	// The sections. One with nothing in it is left out, unless a symbol is
	// there: an object of no size, as int e[0], has an address all the same.
	named := make([]bool, len(f.Sections))
	for _, s := range elfSyms {
		if typ := elf.ST_TYPE(s.Info); typ != elf.STT_SECTION && typ != elf.STT_FILE && int(s.Section) < len(named) {
			named[s.Section] = true
		}
	}
	var sections []*machoSection
	parts := make([][]machoPart, len(f.Sections))
	byName := map[[2]string]*machoSection{}
	// The sections that assembly names are of the type it gives them, and
	// those of a file of assembly are there from the start.
	noted := map[string]*machoSection{}
	for _, n := range notes.sections {
		sec := &machoSection{machoSectionKind: n.machoSectionKind, align: 1}
		if noted[n.elf] = sec; notes.file {
			in := *sec
			if !machoZeroType(in.flags) {
				in.data = []byte{}
			}
			byName[[2]string{in.seg, in.name}] = &in
			sections = append(sections, &in)
		}
	}
	// add puts the bytes from..to of the ELF section i at the end of the
	// section of Mach-O that sec describes, which is made if it is not there.
	// data is nil for zeroes that the file does not hold.
	add := func(i int, from, to uint64, sec *machoSection, data []byte) error {
		name := [2]string{sec.seg, sec.name}
		in := byName[name]
		switch {
		case in == nil:
			if in = sec; data != nil {
				in.data = []byte{} // not nil, which says that the file holds nothing of it
			}
			byName[name] = in
			sections = append(sections, in)
		case (in.flags^sec.flags)&machoSecTypeMask != 0:
			return fmt.Errorf("section %s,%s is of two types: what is in section '%s' cannot be with the rest of it",
				sec.seg, sec.name, f.Sections[i].Name)
		}
		in.flags |= sec.flags
		in.align = max(in.align, sec.align)
		base := alignUp64(in.size, uint64(sec.align))
		if data != nil {
			in.data = append(append(in.data, make([]byte, base-in.size)...), data...)
		}
		in.size = base + to - from
		parts[i] = append(parts[i], machoPart{from, to, in, base})
		return nil
	}
	// The constructors are in sections by priority, which the linker of
	// Linux puts in order: here that is done now. The other sections are in
	// the order of the file, before them.
	order := make([]int, len(f.Sections))
	for i := range order {
		order[i] = i
	}
	rank := func(i int) int {
		if s := f.Sections[i]; s.Type == elf.SHT_INIT_ARRAY {
			return 1 + arrayPriority(s.Name)
		}
		return 0
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(rank(a), rank(b)) })
	for _, i := range order {
		s := f.Sections[i]
		sec, ok := noted[s.Name], true
		if sec != nil {
			in := *sec
			sec, in.align = &in, int(max(s.Addralign, 1))
		} else if sec, ok, err = machoSectionOf(s); err != nil {
			return nil, err
		}
		if !ok || s.Size == 0 && !named[i] {
			continue
		}
		if notes.file && noted[s.Name] == nil {
			return nil, fmt.Errorf("the object file for macOS: section %s is of no section of the assembly", s.Name)
		}
		var data []byte
		if s.Type != elf.SHT_NOBITS {
			if data, err = s.Data(); err != nil {
				return nil, fmt.Errorf("the object file for macOS: section %s: %w", s.Name, err)
			}
			if data == nil {
				data = []byte{} // of no size, and in the file all the same
			}
		}
		if machoZeroType(sec.flags) {
			// A section of zeroes that the program names: what it puts
			// there has no value, or the words are clang's.
			if slices.ContainsFunc(data, func(b byte) bool { return b != 0 }) {
				return nil, fmt.Errorf("virtual section '%s' cannot have non-zero initializers", sec.name)
			}
			data = nil
		}
		from := uint64(0)
		if s.Name == stdRodata && cstringEnd > 0 {
			strs := &machoSection{machoSectionKind: machoStandard("__TEXT", "__cstring"), align: 1}
			if err := add(i, 0, cstringEnd, strs, data[:cstringEnd]); err != nil {
				return nil, err
			}
			if from = cstringEnd; s.Size == cstringEnd {
				continue
			}
			data = data[cstringEnd:]
		}
		if err := add(i, from, s.Size, sec, data); err != nil {
			return nil, err
		}
	}
	// A weak definition that begins its section is moved on by padding, so
	// that Apple's linker can replace it (GAST-185). Symbols, relocations
	// and the tables for the unwinder are placed after this.
	if !notes.subsections {
		machoPadWeakFirst(elfSyms, f, parts, notes)
	}
	// place is where the byte at off of the ELF section i is. The end of a
	// section, which a label may be at, is in its last part.
	place := func(i int, off uint64) (*machoSection, uint64, bool) {
		for n, p := range parts[i] {
			if off >= p.from && (off < p.to || n == len(parts[i])-1 && off == p.to) {
				return p.sec, off - p.from + p.base, true
			}
		}
		return nil, 0, false
	}

	var vars machoThreadVars
	// The symbols. Those of the sections themselves and of the source file
	// say nothing here; one for a place in a section is made when a
	// relocation needs it.
	var syms []*machoSym
	bySym := make([]*machoSym, len(elfSyms))
	for i, s := range elfSyms {
		typ := elf.ST_TYPE(s.Info)
		if typ == elf.STT_SECTION || typ == elf.STT_FILE || s.Name == machoCStringEndSymbol {
			continue
		}
		note := notes.symbols[s.Name]
		m := &machoSym{name: machoName(s.Name), desc: note.desc, used: note.listed}
		local := elf.ST_BIND(s.Info) == elf.STB_LOCAL
		weak := elf.ST_BIND(s.Info) == elf.STB_WEAK
		if !local {
			m.typ, m.group = machoNExt, 1
			if vis := elf.ST_VISIBILITY(s.Other); vis == elf.STV_HIDDEN || vis == elf.STV_INTERNAL {
				m.typ |= machoNPExt
			}
		}
		switch s.Section {
		case elf.SHN_UNDEF:
			// That the program alone sees a symbol which another file
			// defines is said by assembly only (.private_extern): clang
			// writes nothing of it for a declaration in C.
			m.typ, m.group = machoNUndf|machoNExt, 2
			if note.listed && elf.ST_VISIBILITY(s.Other) == elf.STV_HIDDEN {
				m.typ |= machoNPExt
			}
			if weak {
				m.desc |= machoWeakRef
			}
		case elf.SHN_COMMON:
			// The size is the value, and the alignment, which ELF has there,
			// a power of two in the description.
			m.typ, m.group = m.typ&machoNPExt|machoNUndf|machoNExt, 2
			m.desc |= uint16(bits.TrailingZeros64(max(s.Value, 1))) << 8
			m.value = s.Size
			m.used = true
			if a := attrs[s.Name]; a != nil && a.Kept {
				m.desc |= machoNoDeadStrip
			}
		case elf.SHN_ABS:
			m.typ |= machoNAbs
			m.value = s.Value
		default:
			if int(s.Section) >= len(parts) {
				return nil, fmt.Errorf("the object file for macOS: symbol %s is in no section", s.Name)
			}
			sec, off, ok := place(int(s.Section), s.Value)
			if !ok {
				return nil, fmt.Errorf("the object file for macOS: symbol %s is in section %s, which has nothing",
					s.Name, f.Sections[s.Section].Name)
			}
			m.typ |= machoNSect
			m.sect, m.value = sec, off
			if weak {
				m.desc |= machoWeakDef
			}
			if a := attrs[s.Name]; a != nil && a.Kept {
				m.desc |= machoNoDeadStrip
			}
			if typ == elf.STT_TLS {
				syms = append(syms, vars.add(m))
			}
		}
		syms = append(syms, m)
		bySym[i] = m
	}
	if vars.sec != nil {
		// The descriptors of the thread-local variables are a section more.
		vars.sec.size = uint64(len(vars.sec.data))
		sections = append(sections, vars.sec)
		syms = append(syms, vars.boot)
		// They are made after machoPadWeakFirst, so a weak thread-local
		// that is the first descriptor would begin __thread_vars.
		if !notes.subsections {
			machoPadWeakThreadVars(vars.sec, &sections, &syms, vars.boot)
		}
	}
	// What an unwinder needs of the functions of the C code, in the order of
	// the code (machounwind.go).
	var framed []machoFramed
	for i, s := range elfSyms {
		if steps, ok := notes.frames[s.Name]; ok && bySym[i] != nil && bySym[i].sect != nil {
			framed = append(framed, machoFramed{bySym[i], s.Size, steps})
		}
	}
	if len(framed) > 0 {
		order := map[*machoSection]int{}
		for i, sec := range sections {
			order[sec] = i
		}
		slices.SortFunc(framed, func(a, b machoFramed) int {
			return cmp.Or(cmp.Compare(order[a.sym.sect], order[b.sym.sect]), cmp.Compare(a.sym.value, b.sym.value))
		})
		var unwind [2]*machoSection
		for i, kind := range []machoSectionKind{machoCompactUnwind, machoEHFrame} {
			name := [2]string{kind.seg, kind.name}
			if byName[name] == nil {
				byName[name] = &machoSection{machoSectionKind: kind, data: []byte{}}
			}
			unwind[i] = byName[name]
			unwind[i].align = max(unwind[i].align, 8)
		}
		if start := machoUnwind(framed, unwind[0], unwind[1]); start != nil {
			syms = append(syms, start)
		}
		for _, sec := range unwind {
			if sec.size > 0 && !slices.Contains(sections, sec) {
				sections = append(sections, sec)
			}
		}
	}
	// The sections that the file holds no bytes of are the last ones. Those
	// of a file of assembly stay in the order they began in, as an assembler
	// for macOS leaves them, and only their addresses come last (machoWrite).
	if !notes.file {
		slices.SortStableFunc(sections, func(a, b *machoSection) int {
			switch {
			case a.data == nil && b.data != nil:
				return 1
			case b.data == nil && a.data != nil:
				return -1
			}
			return 0
		})
	}
	// A place in a section that no symbol is at: a label in the code.
	type spot struct {
		sec *machoSection
		off uint64
	}
	spots := map[spot]*machoSym{}
	symbolAt := func(i int, off uint64) (*machoSym, error) {
		sec, at, ok := place(i, off)
		if !ok {
			return nil, fmt.Errorf("the object file for macOS: an address in section %s, which has nothing", f.Sections[i].Name)
		}
		if m := spots[spot{sec, at}]; m != nil {
			return m, nil
		}
		m := &machoSym{name: fmt.Sprintf("%s.at%d", machoPrivatePrefix, len(spots)), typ: machoNSect, sect: sec, value: at}
		spots[spot{sec, at}] = m
		syms = append(syms, m)
		return m, nil
	}

	// The relocations.
	for _, rs := range f.Sections {
		if rs.Type != elf.SHT_RELA {
			continue
		}
		data, err := rs.Data()
		if err != nil {
			return nil, fmt.Errorf("the object file for macOS: %s: %w", rs.Name, err)
		}
		for ; len(data) >= 24; data = data[24:] {
			off := binary.LittleEndian.Uint64(data)
			info := binary.LittleEndian.Uint64(data[8:])
			addend := int64(binary.LittleEndian.Uint64(data[16:]))
			rtype, symIndex := elf.R_AARCH64(uint32(info)), int(info>>32)

			sec, at, ok := place(int(rs.Info), off)
			if !ok || sec.data == nil {
				return nil, fmt.Errorf("the object file for macOS: %s has a relocation at %#x, where nothing is", rs.Name, off)
			}
			if symIndex < 1 || symIndex > len(elfSyms) {
				return nil, fmt.Errorf("the object file for macOS: %s names symbol %d, which is none", rs.Name, symIndex)
			}
			sym := bySym[symIndex-1]
			r := machoReloc{addr: uint32(at), length: 2}
			if es := elfSyms[symIndex-1]; elf.ST_TYPE(es.Info) != elf.STT_SECTION {
			} else if uint32(rtype)&(rMachO|rMachLocal) == rMachO|rMachLocal {
				// A section and a distance into it, which assembly leaves
				// so: the word gets the address when the section has one.
				if r.to, r.at, ok = place(int(es.Section), uint64(addend)); !ok {
					return nil, fmt.Errorf("the object file for macOS: an address in section %s, which has nothing", f.Sections[es.Section].Name)
				}
				rtype, addend = rtype&^rMachLocal, 0
			} else if sec.seg == machoDwarfSegment {
				// A distance in another debug section is a number, as the
				// linker of a Mac joins no such sections; an address is to
				// a section, which makes no symbol.
				to, into, ok := place(int(es.Section), uint64(addend))
				switch {
				case !ok:
					return nil, fmt.Errorf("the object file for macOS: an address in section %s, which has nothing", f.Sections[es.Section].Name)
				case rtype == elf.R_AARCH64_ABS32 && to.seg == machoDwarfSegment:
					binary.LittleEndian.PutUint32(sec.data[at:], uint32(into))
				case rtype == elf.R_AARCH64_ABS64 && to.seg != machoDwarfSegment:
					sec.relocs = append(sec.relocs, machoReloc{addr: uint32(at), length: 3, typ: machoRelUnsigned, to: to, at: into})
				default:
					return nil, fmt.Errorf("the object file for macOS: relocation %v to section %s in section %s", rtype, f.Sections[es.Section].Name, sec.name)
				}
				continue
			} else {
				// A section and a distance into it: the place itself.
				if sym, err = symbolAt(int(es.Section), uint64(addend)); err != nil {
					return nil, err
				}
				addend = 0
			}
			if sym == nil && r.to == nil {
				return nil, fmt.Errorf("the object file for macOS: %s names symbol %d, which has no name", rs.Name, symIndex)
			}
			if r.sym = sym; sym != nil {
				sym.used = true
			}

			instr := func(clear uint32) {
				w := binary.LittleEndian.Uint32(sec.data[at:])
				binary.LittleEndian.PutUint32(sec.data[at:], w&^clear)
			}
			if uint32(rtype)&rMachO != 0 {
				// What assembly asks for by its own number (machRel).
				r.typ, r.length = uint8(rtype), uint8(rtype>>8&3)
				n := uint64(1) << r.length
				if at+n > uint64(len(sec.data)) {
					return nil, fmt.Errorf("the object file for macOS: %s has a relocation at %#x, where nothing is", rs.Name, off)
				}
				switch r.typ {
				case machoRelUnsigned, machoRelPointerToGot:
					// What the assembler has for the place stays in it. Of
					// an entry of the table of addresses 4 bytes are the
					// distance to it, and 8 its address.
					r.pcrel = r.typ == machoRelPointerToGot && r.length == 2
					copy(sec.data[at:at+n], binary.LittleEndian.AppendUint64(nil, uint64(addend)))
					addend = 0
				case machoRelSubtractor:
				default:
					return nil, fmt.Errorf("the object file for macOS: relocation %#x in section %s,%s", uint32(rtype), sec.seg, sec.name)
				}
				if addend != 0 {
					return nil, fmt.Errorf("the object file for macOS: %s with a distance of %d", machoRelName(r.typ), addend)
				}
				sec.relocs = append(sec.relocs, r)
				continue
			}
			switch rtype {
			case elf.R_AARCH64_ABS64:
				r.typ, r.length = machoRelUnsigned, 3
				binary.LittleEndian.PutUint64(sec.data[at:], uint64(addend))
				addend = 0
			case elf.R_AARCH64_CALL26, elf.R_AARCH64_JUMP26:
				r.typ, r.pcrel = machoRelBranch26, true
				instr(0x03ffffff)
			case elf.R_AARCH64_ADR_PREL_PG_HI21:
				r.typ, r.pcrel = machoRelPage21, true
				instr(0x60ffffe0)
			case elf.R_AARCH64_ADD_ABS_LO12_NC, elf.R_AARCH64_LDST8_ABS_LO12_NC, elf.R_AARCH64_LDST16_ABS_LO12_NC,
				elf.R_AARCH64_LDST32_ABS_LO12_NC, elf.R_AARCH64_LDST64_ABS_LO12_NC, elf.R_AARCH64_LDST128_ABS_LO12_NC:
				r.typ = machoRelPageOff12
				instr(0x003ffc00)
			case elf.R_AARCH64_ADR_GOT_PAGE:
				r.typ, r.pcrel = machoRelGotPage21, true
				instr(0x60ffffe0)
			case elf.R_AARCH64_LD64_GOT_LO12_NC:
				r.typ = machoRelGotPageOff12
				instr(0x003ffc00)
			case rThreadVarPage21:
				// The two of an access to a thread-local variable
				// (emitThreadAddrTLV): the word that holds the address of the
				// descriptor.
				r.typ, r.pcrel = machoRelTLVPage21, true
				instr(0x60ffffe0)
			case rThreadVarPageOff12:
				r.typ = machoRelTLVPageOff12
				instr(0x003ffc00)
			default:
				return nil, fmt.Errorf("the object file for macOS: it has no relocation for %s, which section %s%s asks for",
					rtype, sec.seg, ","+sec.name)
			}
			if addend != 0 {
				if r.typ != machoRelBranch26 && r.typ != machoRelPage21 && r.typ != machoRelPageOff12 {
					return nil, fmt.Errorf("the object file for macOS: the address of %s is loaded with a distance of %d", sym.name, addend)
				}
				if !machoAddendFits(addend) {
					return nil, fmt.Errorf("the object file for macOS: the distance %d from %s is too far for an instruction", addend, sym.name)
				}
				// It goes before the relocation that it belongs to.
				sec.relocs = append(sec.relocs, machoReloc{addr: r.addr, addend: int32(addend), length: 2, typ: machoRelAddend})
			}
			sec.relocs = append(sec.relocs, r)
		}
	}
	// Sections made after machoPadWeakFirst, and any that still have a weak
	// definition at offset 0, are padded now that their symbols and
	// relocations are placed. Unwind tables hold no such definition.
	if !notes.subsections {
		for _, sec := range sections {
			if sec.flags&machoSecTypeMask == machoSecTLVVariables {
				machoPadWeakThreadVars(sec, &sections, &syms, vars.boot)
				continue
			}
			machoPadWeakPlaced(sec, syms, sections)
		}
	}

	// The symbol table, in its three groups: the local symbols as they came,
	// the others by name. An undefined symbol that nothing names is left out.
	syms = slices.DeleteFunc(syms, func(m *machoSym) bool { return m.group == 2 && !m.used })
	slices.SortStableFunc(syms, func(a, b *machoSym) int {
		if a.group != b.group || a.group == 0 {
			return cmp.Compare(a.group, b.group)
		}
		return strings.Compare(a.name, b.name)
	})
	var groups [3]uint32
	for i, m := range syms {
		m.index = i
		groups[m.group]++
	}
	// Where a place is that the assembly lists: a region, a hint, a pointer
	// of a symbol. A section with nothing in it has no parts, and is there
	// all the same if the file is one of assembly.
	elfIndex := make(map[string]int, len(f.Sections))
	for i, s := range f.Sections {
		elfIndex[s.Name] = i
	}
	where := func(p machoPlace) (*machoSection, uint64, error) {
		if i, ok := elfIndex[p.section]; ok {
			if sec, off, ok := place(i, p.off); ok {
				return sec, off, nil
			}
		}
		if n := noted[p.section]; n != nil && p.off == 0 && byName[[2]string{n.seg, n.name}] != nil {
			return byName[[2]string{n.seg, n.name}], 0, nil
		}
		return nil, 0, fmt.Errorf("the object file for macOS: section %s of the assembly is not in it", p.section)
	}
	return machoWrite(sections, syms, groups, notes, where)
}

// machoThreadVars is the section of the descriptors of the thread-local
// variables that the file defines, __DATA,__thread_vars. A descriptor is three
// words: the address of a function of the system, which an access calls; a
// word that the system keeps for itself; and where the variable is in what a
// thread gets a copy of, which the linker turns into a distance from the start
// of that.
type machoThreadVars struct {
	sec  *machoSection
	boot *machoSym
}

// add makes the descriptor of the variable v, which is where a thread's copy
// of it begins, and puts v at the descriptor: the name of a thread-local
// variable is that of its descriptor, which is what the code and the other
// files refer to. It returns the symbol that the place of the copy gets, with
// a name of its own as clang gives it.
func (t *machoThreadVars) add(v *machoSym) *machoSym {
	if t.sec == nil {
		t.sec = &machoSection{machoSectionKind: machoStandard("__DATA", "__thread_vars"), align: 8}
		t.boot = &machoSym{name: machoThreadBoot, typ: machoNUndf | machoNExt, group: 2, used: true}
	}
	init := &machoSym{name: v.name + machoThreadInit, typ: machoNSect, sect: v.sect, value: v.value, used: true}
	at := uint32(len(t.sec.data))
	t.sec.data = append(t.sec.data, make([]byte, machoThreadVarLen)...)
	t.sec.relocs = append(t.sec.relocs,
		machoReloc{addr: at, sym: t.boot, length: 3, typ: machoRelUnsigned},
		machoReloc{addr: at + 16, sym: init, length: 3, typ: machoRelUnsigned})
	v.sect, v.value = t.sec, uint64(at)
	return init
}

// machoWeakPad is the padding put before a weak definition that would begin
// sec. Code needs 4 bytes; other contents that sat at 0 may need 8, as a
// .quad does. The pad is then a multiple of the section's alignment.
func machoWeakPad(align int, flags uint32) uint64 {
	a := uint64(max(align, 1))
	min := uint64(8)
	if flags&(machoSecPure|machoSecHasCode) != 0 {
		min = 4
	}
	pad := max(a, min)
	if pad%a != 0 {
		pad = alignUp64(pad, a)
	}
	return pad
}

// machoPadWeakFirst puts padding before a weak definition that would begin
// its section, so that the first contents keep the alignment they had at
// offset 0. A label at offset 0 would not do: Apple's linker still sees the
// weak definition as the first thing of the section. Code is filled with a
// trap, other bytes with zeroes; a section of zeroes that the file does not
// hold only grows. A C definition is weak in the ELF symbol; one of assembly
// is weak in the notes.
func machoPadWeakFirst(elfSyms []elf.Symbol, f *elf.File, parts [][]machoPart, notes *machoNotes) {
	at := func(i int, off uint64) (*machoSection, uint64, bool) {
		if i < 0 || i >= len(parts) {
			return nil, 0, false
		}
		for n, p := range parts[i] {
			if off >= p.from && (off < p.to || n == len(parts[i])-1 && off == p.to) {
				return p.sec, off - p.from + p.base, true
			}
		}
		return nil, 0, false
	}
	need := map[*machoSection]bool{}
	for _, s := range elfSyms {
		weak := elf.ST_BIND(s.Info) == elf.STB_WEAK || notes.symbols[s.Name].desc&machoWeakDef != 0
		if !weak {
			continue
		}
		if typ := elf.ST_TYPE(s.Info); typ == elf.STT_SECTION || typ == elf.STT_FILE {
			continue
		}
		switch s.Section {
		case elf.SHN_UNDEF, elf.SHN_COMMON, elf.SHN_ABS:
			continue
		}
		if int(s.Section) >= len(f.Sections) {
			continue
		}
		sec, off, ok := at(int(s.Section), s.Value)
		if ok && off == 0 {
			need[sec] = true
		}
	}
	for sec := range need {
		pad := machoWeakPad(sec.align, sec.flags)
		if sec.data != nil {
			sec.data = append(machoPadBytes(sec, int(pad)), sec.data...)
		}
		sec.size += pad
		for i := range parts {
			for j := range parts[i] {
				if parts[i][j].sec == sec {
					parts[i][j].base += pad
				}
			}
		}
	}
}

// machoPadWeakPlaced puts padding before a weak definition that begins sec,
// after the symbols and the relocations of that section are placed. A
// section that machoPadWeakFirst already moved has no such definition.
func machoPadWeakPlaced(sec *machoSection, syms []*machoSym, sections []*machoSection) {
	if sec == nil {
		return
	}
	for _, m := range syms {
		if m.sect != sec || m.desc&machoWeakDef == 0 || m.value != 0 {
			continue
		}
		pad := machoWeakPad(sec.align, sec.flags)
		if sec.data != nil {
			sec.data = append(machoPadBytes(sec, int(pad)), sec.data...)
		}
		sec.size += pad
		for _, s := range syms {
			if s.sect == sec {
				s.value += pad
			}
		}
		for i := range sec.relocs {
			sec.relocs[i].addr += uint32(pad)
		}
		for _, from := range sections {
			for i := range from.relocs {
				if from.relocs[i].to == sec {
					from.relocs[i].at += pad
				}
			}
		}
		return
	}
}

// machoPadWeakThreadVars puts one unused descriptor before a weak
// thread-local that would begin __DATA,__thread_vars. Eight bytes of
// zeroes would move the weak descriptor off offset 0, and Apple's
// linker then refuses the file: the section is not a multiple of 24.
// The unused descriptor names the bootstrap and a byte of its own in
// __thread_bss, so a linker that walks every descriptor still finds a
// well-formed one.
func machoPadWeakThreadVars(sec *machoSection, sections *[]*machoSection, syms *[]*machoSym, boot *machoSym) {
	if sec == nil {
		return
	}
	for _, m := range *syms {
		if m.sect != sec || m.desc&machoWeakDef == 0 || m.value != 0 {
			continue
		}
		if boot == nil {
			for _, r := range sec.relocs {
				if r.addr == 0 && r.sym != nil {
					boot = r.sym
					break
				}
			}
		}
		if boot == nil {
			return
		}
		pad := uint64(machoThreadVarLen)
		if sec.data != nil {
			sec.data = append(make([]byte, pad), sec.data...)
		}
		sec.size += pad
		for _, s := range *syms {
			if s.sect == sec {
				s.value += pad
			}
		}
		for i := range sec.relocs {
			sec.relocs[i].addr += uint32(pad)
			if sec.relocs[i].to == sec {
				sec.relocs[i].at += pad
			}
		}
		var bss *machoSection
		for _, s := range *sections {
			if s.seg == "__DATA" && s.name == "__thread_bss" {
				bss = s
				break
			}
		}
		if bss == nil {
			bss = &machoSection{machoSectionKind: machoStandard("__DATA", "__thread_bss"), align: 1}
			*sections = append(*sections, bss)
		}
		init := &machoSym{name: "l_tlv_pad" + machoThreadInit, typ: machoNSect, sect: bss, value: bss.size, used: true}
		bss.size++
		boot.used = true
		*syms = append(*syms, init)
		sec.relocs = append(sec.relocs,
			machoReloc{addr: 0, sym: boot, length: 3, typ: machoRelUnsigned},
			machoReloc{addr: 16, sym: init, length: 3, typ: machoRelUnsigned})
		return
	}
}

// machoPadBytes is the padding of n bytes for a section: a trap in code,
// zeroes elsewhere.
func machoPadBytes(sec *machoSection, n int) []byte {
	b := make([]byte, n)
	if sec.flags&(machoSecPure|machoSecHasCode) != 0 {
		nop := []byte{0x00, 0x00, 0x20, 0xd4} // brk #0
		for i := 0; i+4 <= n; i += 4 {
			copy(b[i:], nop)
		}
	}
	return b
}

// machoAddendFits reports whether n is a distance from a symbol that
// ARM64_RELOC_ADDEND can say.
func machoAddendFits(n int64) bool {
	return n == int64(int32(n)<<(32-machoAddendBits)>>(32-machoAddendBits))
}

// machoVersion is a version as a load command has it: 13.4.1 is 0x000d0401.
func machoVersion(v osVersion) uint32 {
	return uint32(v.major)<<16 | uint32(v.minor)<<8 | uint32(v.patch)
}

// machoWrite lays the file out and writes it: the header, the load commands,
// the contents of the sections, their relocations, the indirect symbols, the
// symbols and the names of the symbols. What an assembler for macOS writes of
// the same text is these bytes (LLVM's, which clang has; asmmacho_test.go
// compares them), so the order of everything is that one's.
//
// where says where a place is that the assembly lists.
func machoWrite(sections []*machoSection, syms []*machoSym, groups [3]uint32, notes *machoNotes,
	where func(machoPlace) (*machoSection, uint64, error)) ([]byte, error) {
	const headerLen, segmentLen, sectionLen, buildLen, symtabLen, dysymtabLen, linkeditLen = 32, 72, 80, 24, 24, 80, 16
	if len(sections) > 255 {
		return nil, fmt.Errorf("the object file for macOS: %d sections, and a symbol names its section in one byte", len(sections))
	}
	// The addresses: one section after the other, from 0, and those that
	// the file holds no bytes of after the rest.
	var addr, fileSize uint64
	for _, zeros := range []bool{false, true} {
		for _, s := range sections {
			if (s.data == nil) != zeros {
				continue
			}
			addr = (addr + uint64(s.align) - 1) &^ (uint64(s.align) - 1)
			s.addr = addr
			addr += s.size
			if s.data != nil {
				fileSize = addr
			}
		}
	}
	// An address that a relocation left to the place of a section.
	for _, s := range sections {
		for _, r := range s.relocs {
			if r.to != nil {
				word := s.data[r.addr:][:1<<r.length]
				copy(word, binary.LittleEndian.AppendUint64(nil, r.to.addr+r.at))
			}
		}
	}

	// The indirect symbols: for each section of pointers or stubs the
	// symbols of its entries, one after the other. A pointer to a symbol
	// that no other file sees says so, and names none.
	var indirect []uint32
	if len(notes.indirect) > 0 {
		byName := make(map[string]*machoSym, len(syms))
		for _, m := range syms {
			byName[m.name] = m
		}
		for _, s := range sections {
			kind := s.flags & machoSecTypeMask
			if kind != machoSecNonLazyPointers && kind != machoSecLazyPointers && kind != machoSecSymbolStubs && kind != machoSecTLVPointers {
				continue
			}
			s.indirect = uint32(len(indirect))
			for _, e := range notes.indirect {
				if in, _, err := where(machoPlace{section: e.section}); err != nil {
					return nil, err
				} else if in != s {
					continue
				}
				m := byName[machoName(e.symbol)]
				switch {
				case m == nil:
					return nil, fmt.Errorf("the object file for macOS: the indirect symbol %s is not in the table of symbols", machoName(e.symbol))
				case kind == machoSecNonLazyPointers && m.group == 0 && m.typ&machoNTypeMask == machoNAbs:
					indirect = append(indirect, machoIndirectLocal|machoIndirectAbs)
				case kind == machoSecNonLazyPointers && m.group == 0:
					indirect = append(indirect, machoIndirectLocal)
				default:
					indirect = append(indirect, uint32(m.index))
				}
			}
		}
	}

	// The regions of data among the instructions, each with its address,
	// length and kind, and the hints: the kind, the number of instructions
	// and their addresses, all in LEB128, to a multiple of 8 bytes. Each
	// table has a command that says where it is, if it has anything.
	address := func(p machoPlace) (uint64, error) {
		sec, off, err := where(p)
		if err != nil {
			return 0, err
		}
		return sec.addr + off, nil
	}
	var regions, hints macBytes
	for _, r := range notes.regions {
		at, err := address(r.at)
		if err != nil {
			return nil, err
		}
		regions.u32(uint32(at), uint32(r.length)&0xFFFF|uint32(r.kind)<<16)
	}
	for _, h := range notes.hints {
		hints.uleb(h.kind)
		hints.uleb(uint64(len(h.at)))
		for _, p := range h.at {
			at, err := address(p)
			if err != nil {
				return nil, err
			}
			hints.uleb(at)
		}
	}
	hints.pad(8)
	type table struct {
		command uint32
		bytes   []byte
	}
	tables := slices.DeleteFunc([]table{{machoLCDataInCode, regions}, {machoLCLinkerHint, hints}}, func(t table) bool { return len(t.bytes) == 0 })

	// What the file asks the linker for, each a command of its own.
	var options []macBytes
	for _, o := range notes.options {
		var c macBytes
		c.u32(uint32(len(o)))
		for _, arg := range o {
			c = append(append(c, arg...), 0)
		}
		c.pad(8)
		options = append(options, c)
	}
	commands := 4 + len(tables) + len(options)
	commandsLen := segmentLen + sectionLen*len(sections) + buildLen + symtabLen + dysymtabLen + linkeditLen*len(tables)
	for _, c := range options {
		commandsLen += 8 + len(c)
	}
	contents := uint64(headerLen + commandsLen)

	relocOff := (contents + fileSize + 7) &^ 7
	indirectOff := relocOff
	for _, s := range sections {
		indirectOff += uint64(len(s.relocs)) * machoRelocLen
	}
	tableOff := indirectOff
	for _, t := range tables {
		indirectOff += uint64(len(t.bytes))
	}
	symOff := indirectOff + uint64(len(indirect))*4
	strOff := symOff + uint64(len(syms))*machoNlistLen
	names, nameAt := machoStrings(syms)

	out := make([]byte, 0, strOff+uint64(len(names)))
	u32 := func(vs ...uint32) {
		for _, v := range vs {
			out = binary.LittleEndian.AppendUint32(out, v)
		}
	}
	u64 := func(vs ...uint64) {
		for _, v := range vs {
			out = binary.LittleEndian.AppendUint64(out, v)
		}
	}
	name16 := func(s string) {
		var b [16]byte
		copy(b[:], s)
		out = append(out, b[:]...)
	}
	pad := func(to uint64) {
		out = append(out, make([]byte, to-uint64(len(out)))...)
	}

	// mach_header_64
	flags := uint32(0)
	if notes.subsections {
		flags = machoSubsectionsViaSymbols
	}
	u32(machoMagic64, machoCPUArm64, 0, machoTypeObject, uint32(commands), uint32(commandsLen), flags, 0)
	// LC_SEGMENT_64, and its sections
	u32(machoLCSegment64, uint32(segmentLen+sectionLen*len(sections)))
	name16("")
	u64(0, addr, contents, fileSize)
	u32(7, 7, uint32(len(sections)), 0)
	at := relocOff
	for _, s := range sections {
		name16(s.name)
		name16(s.seg)
		u64(s.addr, s.size)
		offset, relocs := uint32(0), uint32(0)
		if s.data != nil {
			offset = uint32(contents + s.addr)
		}
		if len(s.relocs) > 0 {
			relocs = uint32(at)
		}
		u32(offset, uint32(bits.TrailingZeros(uint(s.align))), relocs, uint32(len(s.relocs)), s.flags, s.indirect, s.stub, 0)
		at += uint64(len(s.relocs)) * machoRelocLen
	}
	// LC_BUILD_VERSION: the oldest system and the SDK whose headers were
	// read. Without an SDK that is said to be the one of the oldest system.
	// Assembly may say both itself.
	build := machoBuild{minOS: macosMin, sdk: macHeaders.version}
	if build.sdk == (osVersion{}) {
		build.sdk = macosMin
	}
	if notes.build != nil {
		build = *notes.build
	}
	u32(machoLCBuildVersion, buildLen, machoPlatformMacOS, machoVersion(build.minOS), machoVersion(build.sdk), 0)
	// LC_DATA_IN_CODE and LC_LINKER_OPTIMIZATION_HINT, if the file has them
	for _, t := range tables {
		u32(t.command, linkeditLen, uint32(tableOff), uint32(len(t.bytes)))
		tableOff += uint64(len(t.bytes))
	}
	// LC_SYMTAB
	u32(machoLCSymtab, symtabLen, uint32(symOff), uint32(len(syms)), uint32(strOff), uint32(len(names)))
	// LC_DYSYMTAB: the three groups and the indirect symbols, and nothing of
	// what only a program has.
	u32(machoLCDysymtab, dysymtabLen, 0, groups[0], groups[0], groups[1], groups[0]+groups[1], groups[2])
	u32(make([]uint32, 6)...)
	if len(indirect) > 0 {
		u32(uint32(indirectOff), uint32(len(indirect)))
	} else {
		u32(0, 0)
	}
	u32(make([]uint32, 4)...)
	// LC_LINKER_OPTION
	for _, c := range options {
		u32(machoLCLinkerOption, uint32(8+len(c)))
		out = append(out, c...)
	}

	for _, s := range sections {
		if s.data != nil {
			pad(contents + s.addr)
			out = append(out, s.data...)
		}
	}
	pad(relocOff)
	for _, s := range sections {
		// From the highest address down, as an assembler for macOS writes
		// them; an addend, and the symbol that a difference is counted
		// from, stay before the relocation that they belong to.
		for i := len(s.relocs) - 1; i >= 0; i-- {
			first := i
			if i > 0 && (s.relocs[i-1].typ == machoRelAddend || s.relocs[i-1].typ == machoRelSubtractor) {
				first = i - 1
			}
			for _, r := range s.relocs[first : i+1] {
				word := uint32(r.addend) & (1<<machoAddendBits - 1)
				switch {
				case r.sym != nil:
					word = uint32(r.sym.index) | 1<<27 // r_extern
				case r.to != nil:
					word = uint32(slices.Index(sections, r.to) + 1)
				}
				if r.pcrel {
					word |= 1 << 24
				}
				u32(r.addr, word|uint32(r.length)<<25|uint32(r.typ)<<28)
			}
			i = first
		}
	}
	for _, t := range tables {
		out = append(out, t.bytes...)
	}
	u32(indirect...)
	for i, m := range syms {
		sect, value := uint8(0), m.value
		if m.sect != nil {
			sect = uint8(slices.Index(sections, m.sect) + 1)
			value += m.sect.addr
		}
		u32(nameAt[i])
		out = append(out, m.typ, sect)
		out = binary.LittleEndian.AppendUint16(out, m.desc)
		u64(value)
	}
	return append(out, names...), nil
}

// machoStrings is the table of the names of the symbols, and where the name of
// each is in it. No name is at 0. The names are in the order that LLVM puts
// them in, which lets one name end another: sorted from their last characters
// on, the greater first, so that a name follows any that it is the end of and
// has no bytes of its own.
func machoStrings(syms []*machoSym) (table []byte, at []uint32) {
	sorted := make([]string, 0, len(syms))
	for _, m := range syms {
		sorted = append(sorted, m.name)
	}
	slices.SortFunc(sorted, func(a, b string) int {
		for i := 1; i <= len(a) && i <= len(b); i++ {
			if c := cmp.Compare(b[len(b)-i], a[len(a)-i]); c != 0 {
				return c
			}
		}
		return cmp.Compare(len(b), len(a))
	})
	table = []byte{0}
	where := make(map[string]uint32, len(sorted))
	previous := ""
	for _, name := range slices.Compact(sorted) {
		if strings.HasSuffix(previous, name) {
			where[name] = uint32(len(table) - len(name) - 1)
			continue
		}
		where[name] = uint32(len(table))
		table = append(append(table, name...), 0)
		previous = name
	}
	for len(table)%8 != 0 {
		table = append(table, 0)
	}
	for _, m := range syms {
		at = append(at, where[m.name])
	}
	return table, at
}

// cStringsFirst puts the string literals that are C strings before the others,
// and counts them. A linker for macOS takes the section __cstring apart at
// every 0 and keeps one of each string, so only a literal of chars that has no
// 0 but its last can be there: one of wide characters, or with a 0 in it, is
// a constant like any other.
func cStringsFirst(lits []IRStrLit) ([]IRStrLit, int) {
	isC := func(sl IRStrLit) bool {
		size, _ := scalarSize(sl.Elem)
		return size == 1 && !strings.Contains(sl.Content, "\x00")
	}
	sorted := slices.Clone(lits)
	slices.SortStableFunc(sorted, func(a, b IRStrLit) int {
		switch ca, cb := isC(a), isC(b); {
		case ca && !cb:
			return -1
		case cb && !ca:
			return 1
		}
		return 0
	})
	n := 0
	for n < len(sorted) && isC(sorted[n]) {
		n++
	}
	return sorted, n
}

// rodataAlign is an alignment that is enough for the read-only data of the
// file: the string literals and the constants.
func (irp *IRProgram) rodataAlign() int {
	align := 8
	for _, g := range irp.Globals {
		if !g.IsExtern && g.ReadOnly {
			align = max(align, g.Align)
		}
	}
	for _, sl := range irp.StrLits {
		size, _ := scalarSize(sl.Elem)
		align = max(align, size)
	}
	return align
}

// strLitSymbol is the name of the symbol of a string literal. In ELF it is a
// local symbol that may have the name of another. Mach-O has no place for two
// symbols of one name where a relocation names its symbol, so there it is a
// name that no C program has: .str3, which is written l_.str3, as clang's is.
func strLitSymbol(label string) string {
	if targetSystem.format == formatMachO {
		return "." + label
	}
	return label
}
