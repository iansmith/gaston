// linker.go — gaston simple ARM64 ELF linker.
//
// Reads one or more ET_REL (.o) files produced by objgen.go (or compatible
// ARM64 object files), links them with built-in gaston runtime helpers, and
// writes a Linux ARM64 ET_EXEC binary.
//
// Linking steps:
//  1. Parse each .o file: extract .text, .rodata, .data, .bss, symbols, rela.
//  2. Emit runtime helpers (_start, sbrk, POSIX syscalls) into a codeBuilder.
//     In musl mode (linkOptions.musl) emit the musl primitives instead.
//  3. Append each file's .text as raw words to the codeBuilder.
//  4. Build a global symbol table (VA for every defined symbol).
//  5. Apply relocations (to code: linkreloc.go; to data: ABS64 and PREL32).
//  6. Write the final ET_EXEC ELF.
package main

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// resolveLib searches for libname.a in the given directories.
// Returns the full path to the first match, or an error if not found.
func resolveLib(name string, searchPaths []string) (string, error) {
	filename := "lib" + name + ".a"
	for _, dir := range searchPaths {
		path := dir + "/" + filename
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}
	return "", fmt.Errorf("cannot find -l%s (searched: %v)", name, searchPaths)
}

// linkerLoadBase is the virtual base address for the output ET_EXEC.
const linkerLoadBase = uint64(0x400000)

// objFile holds parsed data for one input .o file.
type objFile struct {
	path        string
	execStack   bool   // it asks for an executable stack (nestedlink.go)
	textData    []byte // raw .text bytes
	rodataData  []byte // raw .rodata bytes
	dataData    []byte // raw .data bytes
	bssSize     uint64 // .bss size in bytes (SHT_NOBITS has no data)
	syms        []lnkSym
	relas       []lnkRela // .rela.text entries
	rodataRelas []lnkRela // .rela.rodata entries
	dataRelas   []lnkRela // .rela.data entries
	chunks      []*dataChunk
	debug       []*debugSection // for a debugger (debugsections.go)

	// Alignments the sections ask for (sh_addralign), 0 if there is no section.
	textAlign, rodataAlign, dataAlign, bssAlign uint64

	textStarts []uint64 // where the sections begin that are folded into textData

	// unsupported describes parts of the file the linker does not handle and
	// the program may need. Any entry fails a link that includes the file.
	unsupported []string

	// Set during layout:
	textBaseWord int    // word offset of this file's .text in the merged codeBuilder
	rodataOff    uint64 // byte offset within merged rodata
	dataOff      uint64 // byte offset within merged data
	bssOff       uint64 // byte offset within merged bss

	// fromArchive marks lazily-pulled archive members. Two strong definitions
	// of a name are an error, as with GNU ld, except that a user object's wins
	// over an archive member's with a warning.
	fromArchive bool
	archive     string // the archive that such a member is of
}

// lnkSym is one symbol table entry (simplified).
type lnkSym struct {
	name    string
	value   uint64 // byte offset within section (or 0 for SHN_UNDEF)
	size    uint64
	secName string        // ".text", ".rodata", ".data", ".bss", "COMMON", absSection, or "" for undef
	dropped string        // set for a symbol of a section that is not linked (secName is ""): the section
	debug   *debugSection // set for a symbol of a debug section, which is dropped as far as the program goes
	chunk   *dataChunk    // set for a symbol of a custom data section; secName is ".data"
	binding elf.SymBind
	typ     elf.SymType
	vis     elf.SymVis
}

// describe names a symbol in an error message.
func (s lnkSym) describe() string {
	if s.typ == elf.STT_SECTION && s.name == "" {
		return "a section symbol"
	}
	return "'" + s.name + "'"
}

// relocName names a relocation type.
func relocName(rtype uint32) string {
	if s := elf.R_AARCH64(rtype).String(); !strings.Contains(s, "+") {
		return s
	}
	return strconv.Itoa(int(rtype)) // debug/elf does not know it
}

// lnkRela is one RELA record for .rela.text.
type lnkRela struct {
	offset uint64 // byte offset within this file's .text
	symIdx uint32 // index into this file's syms slice
	rtype  uint32 // elf.R_AARCH64
	addend int64
}

// Section types that debug/elf has no names for: compact relocations.
const (
	shtRelr elf.SectionType = 19
	shtCrel elf.SectionType = 0x40000014
)

// absSection is the secName of an absolute symbol: its value is its address.
const absSection = "*ABS*"

// Limits that keep the layout arithmetic far from overflow.
const (
	maxSectionAlign = 1 << 28
	maxObjectSize   = 1 << 40
)

// commonInfo carries the merged size/alignment of a COMMON (tentative) symbol.
type commonInfo struct{ size, align uint64 }

// isLinkableDef reports whether sym is a named definition that satisfies
// references and belongs in a symbol index. Both strong (STB_GLOBAL) and
// weak (STB_WEAK) definitions qualify: per ELF gABI a weak def is a real
// definition — it satisfies references and prevents archive pulls — even
// though strong defs and COMMONs win at precedence.
func isLinkableDef(sym lnkSym) bool {
	return (sym.binding == elf.STB_GLOBAL || sym.binding == elf.STB_WEAK) &&
		sym.secName != "" && sym.name != ""
}

// sectionVA computes the linked VA of a symbol defined in one of the
// storage sections, from its object's placement in the merged layout.
// ok=false for any other symbol (COMMON, undefined).
func sectionVA(obj *objFile, sym lnkSym, codeBase, rodataBase, dataBase, bssBase uint64) (uint64, bool) {
	if sym.chunk != nil {
		_, base := sym.chunk.merged(nil, nil, rodataBase, dataBase)
		return base + sym.chunk.off + sym.value, true
	}
	switch sym.secName {
	case absSection:
		return sym.value, true
	case ".text":
		return codeBase + uint64(obj.textBaseWord)*4 + sym.value, true
	case ".rodata":
		return rodataBase + obj.rodataOff + sym.value, true
	case ".data":
		return dataBase + obj.dataOff + sym.value, true
	case ".bss":
		return bssBase + obj.bssOff + sym.value, true
	}
	return 0, false
}

// weakInterposedVA implements gABI interposition for weak definitions: if
// sym is a weak def in obj but the chosen winner for its name lives
// elsewhere (a strong def, a COMMON, or an earlier weak def), the object's
// own references must resolve to the winner's VA, not the local dead copy.
// Returns va unchanged when sym is not a weak def or is itself the winner.
func weakInterposedVA(obj *objFile, sym lnkSym, weakDef map[string]*objFile, symVA map[string]uint64, va uint64) uint64 {
	if sym.binding != elf.STB_WEAK || sym.secName == "" || sym.name == "" {
		return va
	}
	if w, ok := weakDef[sym.name]; ok && w == obj {
		return va // this object holds the winning weak def
	}
	return symVA[sym.name] // loser (or suppressed by strong/COMMON): use the winner
}

// loadObjFile reads and parses an ET_REL file from disk.
func loadObjFile(path string) (*objFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("linker: open %s: %w", path, err)
	}
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("linker: open %s: %w", path, err)
	}
	return parseObjELF(path, f)
}

// loadObjFromBytes parses an ET_REL object from an in-memory byte slice
// (used when extracting members from an ar archive).
func loadObjFromBytes(name string, data []byte) (*objFile, error) {
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("linker: parse %s: %w", name, err)
	}
	return parseObjELF(name, f)
}

// parseObjELF extracts sections, symbols, and relocations from an ELF file,
// which the object keeps: debug sections are read when they are joined.
func parseObjELF(path string, f *elf.File) (*objFile, error) {
	if f.Type != elf.ET_REL {
		return nil, fmt.Errorf("linker: %s is not an ET_REL object file", path)
	}

	if f.Machine != elf.EM_AARCH64 || f.Class != elf.ELFCLASS64 || f.Data != elf.ELFDATA2LSB {
		return nil, fmt.Errorf("linker: %s is for another machine (%v, %v, %v)", path, f.Machine, f.Class, f.Data)
	}
	if len(f.Sections) >= int(elf.SHN_LORESERVE) {
		return nil, fmt.Errorf("linker: %s has too many sections (%d)", path, len(f.Sections))
	}

	obj := &objFile{path: path}
	unsupported := func(format string, args ...any) {
		obj.unsupported = append(obj.unsupported, fmt.Sprintf(format, args...))
	}

	// The first section of each standard name and kind. Any other section goes
	// through the general case below.
	standard := make(map[int]string) // by section index
	for name, kind := range map[string]struct {
		typ   elf.SectionType
		flags elf.SectionFlag
	}{
		".text":   {elf.SHT_PROGBITS, elf.SHF_ALLOC | elf.SHF_EXECINSTR},
		".rodata": {elf.SHT_PROGBITS, elf.SHF_ALLOC},
		".data":   {elf.SHT_PROGBITS, elf.SHF_ALLOC | elf.SHF_WRITE},
		".bss":    {elf.SHT_NOBITS, elf.SHF_ALLOC | elf.SHF_WRITE},
	} {
		const relevant = elf.SHF_ALLOC | elf.SHF_WRITE | elf.SHF_EXECINSTR | elf.SHF_TLS
		for i, sec := range f.Sections {
			if sec.Name != name || sec.Type != kind.typ || sec.Flags&relevant != kind.flags {
				continue
			}
			standard[i] = name
			if name == ".bss" {
				obj.bssSize, obj.bssAlign = sec.Size, sec.Addralign
				break
			}
			data, err := sec.Data()
			if err != nil {
				return nil, fmt.Errorf("linker: %s %s: %w", path, name, err)
			}
			switch name {
			case ".text":
				obj.textData, obj.textAlign = data, sec.Addralign
			case ".rodata":
				obj.rodataData, obj.rodataAlign = data, sec.Addralign
			case ".data":
				obj.dataData, obj.dataAlign = data, sec.Addralign
			}
			break
		}
	}

	// ── custom allocatable sections ───────────────────────────────────────
	// Code and zero-initialized sections are folded into .text and .bss: the
	// bytes are appended, and symbols and relocations rebased below. Data
	// sections stay separate, because the pieces of one section must end up
	// next to each other in the output (see layoutChunks).
	type foldInfo struct {
		target string // ".text" or ".bss"; ".data" for a chunk
		off    uint64 // byte offset of the folded section within the target
		chunk  *dataChunk
	}
	folds := make(map[uint16]foldInfo)
	debug := make(map[int]*debugSection) // by section index
	for i, sec := range f.Sections {
		switch sec.Type {
		case shtRelr, shtCrel, elf.SHT_SYMTAB_SHNDX:
			unsupported("section %s of type %v", sec.Name, sec.Type)
			continue
		}
		if sec.Name == ".note.GNU-stack" && sec.Flags&elf.SHF_EXECINSTR != 0 {
			obj.execStack = true
		}
		if isDebugSection(sec) {
			debug[i] = &debugSection{sec: sec}
			obj.debug = append(obj.debug, debug[i])
			continue
		}
		// Notes describe the object to tools. The one that gcc marks as part of
		// the program, .note.gnu.property, only enables optional checks.
		if sec.Flags&elf.SHF_ALLOC == 0 || sec.Type == elf.SHT_NOTE {
			continue
		}
		if sec.Flags&(elf.SHF_COMPRESSED|elf.SHF_OS_NONCONFORMING) != 0 {
			unsupported("section %s with flags %v", sec.Name, sec.Flags)
			continue
		}
		if sec.Addralign&(sec.Addralign-1) != 0 || sec.Addralign > maxSectionAlign || sec.Size > maxObjectSize {
			unsupported("section %s with alignment %d and size %d", sec.Name, sec.Addralign, sec.Size)
			continue
		}
		if standard[i] != "" {
			continue
		}
		if n := sec.Name; sec.Size > 0 && (n == ".init" || n == ".fini" || n == ".ctors" || n == ".dtors" ||
			strings.HasPrefix(n, ".ctors.") || strings.HasPrefix(n, ".dtors.")) {
			unsupported("section %s, which nothing runs", n)
			continue
		}
		switch sec.Type {
		case elf.SHT_PROGBITS, elf.SHT_NOBITS, elf.SHT_INIT_ARRAY, elf.SHT_FINI_ARRAY, elf.SHT_PREINIT_ARRAY:
		default:
			unsupported("section %s of type %v", sec.Name, sec.Type)
			continue
		}
		if sec.Flags&elf.SHF_EXECINSTR != 0 && (sec.Type != elf.SHT_PROGBITS || sec.Flags&(elf.SHF_WRITE|elf.SHF_TLS) != 0) {
			unsupported("section %s of type %v with flags %v", sec.Name, sec.Type, sec.Flags)
			continue
		}
		switch {
		case sec.Flags&elf.SHF_EXECINSTR != 0:
			obj.textAlign = max(obj.textAlign, sec.Addralign)
			obj.textData = padText(obj.textData, max(sec.Addralign, 4))
			off := uint64(len(obj.textData))
			d, err2 := sec.Data()
			if err2 != nil {
				return nil, fmt.Errorf("linker: %s %s: %w", path, sec.Name, err2)
			}
			obj.textData = append(obj.textData, d...)
			obj.textStarts = append(obj.textStarts, off)
			folds[uint16(i)] = foldInfo{target: ".text", off: off}
		case sec.Type == elf.SHT_NOBITS && sec.Flags&elf.SHF_TLS != 0:
			ch := &dataChunk{section: sec.Name, size: sec.Size, align: max(sec.Addralign, 1), tls: true, zero: true}
			obj.chunks = append(obj.chunks, ch)
			folds[uint16(i)] = foldInfo{target: ".data", chunk: ch}
		case sec.Type == elf.SHT_NOBITS && !isCIdent(sec.Name):
			obj.bssAlign = max(obj.bssAlign, sec.Addralign)
			off := alignUp64(obj.bssSize, max(sec.Addralign, 16))
			obj.bssSize = off + sec.Size
			folds[uint16(i)] = foldInfo{target: ".bss", off: off}
		default:
			// Zero-initialized data gets bytes too where __start_NAME and
			// __stop_NAME may refer to the section.
			d := []byte(nil)
			if sec.Type != elf.SHT_NOBITS {
				var err2 error
				if d, err2 = sec.Data(); err2 != nil {
					return nil, fmt.Errorf("linker: %s %s: %w", path, sec.Name, err2)
				}
			}
			ch := &dataChunk{section: sec.Name, data: d, size: sec.Size, align: max(sec.Addralign, 1), tls: sec.Flags&elf.SHF_TLS != 0}
			ch.readOnly = sec.Type == elf.SHT_PROGBITS && sec.Flags&(elf.SHF_WRITE|elf.SHF_TLS) == 0
			obj.chunks = append(obj.chunks, ch)
			folds[uint16(i)] = foldInfo{target: ".data", chunk: ch}
		}
	}

	// Parse raw .symtab (to avoid off-by-one issues with f.Symbols()).
	symtabSec := f.Section(".symtab")
	strtabSec := f.Section(".strtab")
	if symtabSec != nil && strtabSec != nil {
		symData, err2 := symtabSec.Data()
		if err2 != nil {
			return nil, fmt.Errorf("linker: %s .symtab: %w", path, err2)
		}
		strData, err2 := strtabSec.Data()
		if err2 != nil {
			return nil, fmt.Errorf("linker: %s .strtab: %w", path, err2)
		}
		if len(symData)%24 != 0 {
			return nil, fmt.Errorf("linker: %s: .symtab has %d bytes, not a multiple of 24", path, len(symData))
		}
		numSyms := len(symData) / 24
		for i := 0; i < numSyms; i++ {
			raw := symData[i*24 : i*24+24]
			nameOff := binary.LittleEndian.Uint32(raw[0:4])
			info := raw[4]
			shndx := binary.LittleEndian.Uint16(raw[6:8])
			value := binary.LittleEndian.Uint64(raw[8:16])
			size := binary.LittleEndian.Uint64(raw[16:24])

			// Extract NUL-terminated name from strtab.
			if nameOff != 0 && uint64(nameOff) >= uint64(len(strData)) {
				return nil, fmt.Errorf("linker: %s: the name of symbol %d is outside .strtab", path, i)
			}
			name := ""
			if nameOff != 0 {
				end := int(nameOff)
				for end < len(strData) && strData[end] != 0 {
					end++
				}
				name = string(strData[nameOff:end])
			}

			binding := elf.SymBind(info >> 4)
			typ := elf.SymType(info & 0xF)

			secName, dropped := "", ""
			var chunk *dataChunk
			fi, folded := folds[shndx]
			switch {
			case shndx == uint16(elf.SHN_UNDEF):
			case shndx == uint16(elf.SHN_COMMON):
				// Tentative definition: value = alignment, size = byte size.
				secName = "COMMON"
				if value&(value-1) != 0 || value > maxSectionAlign || size > maxObjectSize {
					unsupported("common symbol '%s' with alignment %d and size %d", name, value, size)
				}
				if binding == elf.STB_WEAK || typ == elf.STT_TLS {
					unsupported("common symbol '%s' of type %v and binding %v", name, typ, binding)
				}
			case shndx == uint16(elf.SHN_ABS):
				secName = absSection
			case folded:
				// Symbol in a folded custom section: rebase into the target.
				secName = fi.target
				value += fi.off
				chunk = fi.chunk
			case standard[int(shndx)] != "":
				secName = standard[int(shndx)]
			case int(shndx) < len(f.Sections):
				dropped = f.Sections[shndx].Name
			default:
				unsupported("symbol '%s' with section index %#x", name, shndx)
			}
			switch binding {
			case elf.STB_LOCAL, elf.STB_GLOBAL, elf.STB_WEAK:
			default:
				unsupported("symbol '%s' of binding %v", name, binding)
			}
			if typ == elf.STT_GNU_IFUNC && secName != "" {
				unsupported("indirect function '%s' (STT_GNU_IFUNC)", name)
			}

			obj.syms = append(obj.syms, lnkSym{
				name:    name,
				value:   value,
				size:    size,
				secName: secName,
				dropped: dropped,
				debug:   debug[int(shndx)],
				chunk:   chunk,
				binding: binding,
				typ:     typ,
				vis:     elf.SymVis(raw[5] & 3),
			})
		}
	}

	// Relocation sections name the section they patch in sh_info.
	for _, sec := range f.Sections {
		if sec.Type != elf.SHT_RELA && sec.Type != elf.SHT_REL {
			continue
		}
		if int(sec.Info) >= len(f.Sections) {
			unsupported("relocation section %s for section %d", sec.Name, sec.Info)
			continue
		}
		if d := debug[int(sec.Info)]; d != nil {
			d.relaSec = sec
			continue
		}
		if f.Sections[sec.Info].Flags&elf.SHF_ALLOC == 0 {
			continue // a comment and the like
		}
		target := standard[int(sec.Info)]
		fi, folded := folds[uint16(sec.Info)]
		if sec.Type == elf.SHT_REL || !folded && target != ".text" && target != ".rodata" && target != ".data" {
			if sec.Size > 0 {
				unsupported("relocation section %s", sec.Name)
			}
			continue
		}
		relas, err := readRelas(sec)
		if err != nil {
			return nil, fmt.Errorf("linker: %s: %w", path, err)
		}
		for i := range relas {
			relas[i].offset += fi.off
		}
		switch {
		case fi.chunk != nil:
			fi.chunk.relas = relas
		case target == ".text" || fi.target == ".text":
			obj.relas = append(obj.relas, relas...)
		case target == ".rodata":
			obj.rodataRelas = append(obj.rodataRelas, relas...)
		case target == ".data":
			obj.dataRelas = append(obj.dataRelas, relas...)
		default:
			unsupported("relocation section %s", sec.Name)
		}
	}

	return obj, nil
}

// readRelas reads a section of relocations with addends.
func readRelas(sec *elf.Section) ([]lnkRela, error) {
	data, err := sec.Data()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", sec.Name, err)
	}
	if len(data)%24 != 0 {
		return nil, fmt.Errorf("%s has %d bytes, not a multiple of 24", sec.Name, len(data))
	}
	relas := make([]lnkRela, 0, len(data)/24)
	for ; len(data) >= 24; data = data[24:] {
		info := binary.LittleEndian.Uint64(data[8:])
		relas = append(relas, lnkRela{
			offset: binary.LittleEndian.Uint64(data),
			symIdx: uint32(info >> 32),
			rtype:  uint32(info),
			addend: int64(binary.LittleEndian.Uint64(data[16:])),
		})
	}
	return relas, nil
}

const noStdioInit = "__no_stdio_init"

// emitPicolibcRuntime emits the runtime that every non-musl link gets: _start,
// sbrk, the POSIX syscall wrappers and setjmp/longjmp.
//
// These programs have a single thread, so its thread-local storage can be the
// template itself, which lies in writable memory. With setTP, _start loads the
// thread pointer that puts it there, the address named tpGlobalName. With
// lseFlag it sets the flag of lseatomics.go. With setEnviron it stores the
// address of the kernel's environment in environ (environ.go), before the
// constructors run.
func emitPicolibcRuntime(setTP, lseFlag, setEnviron bool) *codeBuilder {
	// The code refers to two addresses that the linker fills in after layout
	// (resolveAddrs): sbrk's current-break pointer sbrk_cur_brk, which lives
	// in BSS, and the thread pointer.
	cb := newCodeBuilder(nil)
	gen := &elfGen{
		cb:            cb,
		pendingParams: make([]paramArg, 0, 8),
		isGlobalPtr:   make(map[string]bool),
		funcRetType:   make(map[string]TypeKind),
	}

	// _start: environ = envp; __posix_stdio_init(); the constructors
	// (initfini.go); exit(main(argc, argv, envp)). At entry SP points at argc,
	// followed by the argv pointers, their null and the environment's.
	cb.defineLabel("_start")
	if lseFlag {
		emitLSEInit(cb)
	}
	if setTP {
		cb.emitAddr(regX9, addrOfGlobal, tpGlobalName)
		cb.emit(encMSRTPIDR(regX9))
	}
	if setEnviron {
		emitEnvp(cb, regX10)
		cb.emitAddr(regX9, addrOfGlobal, "environ")
		cb.emit(encSTRuoff(regX10, regX9, 0))
	}
	cb.emitBL("__posix_stdio_init")
	emitInitArrays(cb)
	emitEnvp(cb, regX2)
	cb.emit(encLDRuoff(regX0, regSP, 0))
	cb.emit(encADDimm(regX1, regSP, 8))
	cb.emitBL("main")
	cb.emitBL("exit")
	// Stands in for __posix_stdio_init in a link without the archive.
	cb.defineLabel(noStdioInit)
	cb.emit(encRET())
	emitExitFini(cb)

	gen.emitSbrkFn()
	gen.emitPosixSyscalls()
	gen.emitSetjmpFns()
	return cb
}

// link reads the object and archive files at inputpaths, links them, and
// writes ET_EXEC to outpath.  Files ending in ".a", and those that begin as an
// ar archive does whatever their name, are treated as ar archives
// and their members are lazy-linked (only included when they resolve an
// otherwise-undefined symbol).
func link(outpath string, inputpaths []string) error {
	return linkWithObjs(outpath, nil, inputpaths)
}

// linkOptions selects how the linker completes a program.
type linkOptions struct {
	// musl links against musl instead of picolibc. The linker supplies musl's
	// _start shim and arch primitives (muslprims.go), each only when it is
	// referenced and undefined, and none of the picolibc runtime (_start
	// calling main, sbrk, POSIX wrappers, setjmp).
	musl bool
	// noStdLib (-nostdlib) leaves out the picolibc runtime too; only the
	// routines that musl mode has for what the objects reference remain.
	noStdLib bool
	// noStartFiles leaves out _start: the program has its own.
	noStartFiles bool
	// verbose names the archive members as they are pulled.
	verbose bool
	// stack is "execstack" or "noexecstack" if -z says one, and
	// noStackWarning is --no-warn-execstack (nestedlink.go).
	stack          string
	noStackWarning bool
	// mapFile is where to write the link map (linkmap.go), "" for none.
	mapFile string
	// a53 is what to do about erratum 843419 (erratum.go).
	a53 a53Fix
	// dyn asks for a dynamic executable or a shared library (dynlink.go); nil
	// for a static executable at a fixed address.
	dyn *dynOptions
	// keepSyms says which symbols the output names (execsymtab.go).
	keepSyms symKeep
	// noDebug leaves out the sections for a debugger (debugsections.go).
	noDebug bool
}

// linkWithObjs links pre-loaded objects (preObjs) together with objects/archives
// loaded from inputpaths, and writes the final ET_EXEC to outpath.
func linkWithObjs(outpath string, preObjs []*objFile, inputpaths []string) error {
	return linkWithOptions(outpath, preObjs, inputpaths, linkOptions{})
}

// linkWithOptions is linkWithObjs with an explicit link mode.
func linkWithOptions(outpath string, preObjs []*objFile, inputpaths []string, opts linkOptions) (result error) {
	// ── phase 1: load .o files; collect .a archives ────────────────────────
	objs := append([]*objFile(nil), preObjs...)
	type archiveState struct {
		members []arMember
		symMap  map[string]int // symbol name → member index
		used    []bool         // which members have been pulled in
		path    string
	}
	var archives []archiveState

	for _, p := range inputpaths {
		if strings.HasSuffix(p, ".a") || isArchiveFile(p) {
			members, symMap, err := archiveRead(p)
			if err != nil {
				return err
			}
			archives = append(archives, archiveState{
				members: members,
				symMap:  symMap,
				used:    make([]bool, len(members)),
				path:    p,
			})
		} else {
			obj, err := loadObjFile(p)
			if err != nil {
				return err
			}
			objs = append(objs, obj)
		}
	}

	// ── phase 2: lazy-link archive members ────────────────────────────────
	// Force-pull symbols referenced by _start helper code that aren't in user objects.
	runtime := !opts.musl && !opts.noStdLib
	forceSyms := []string{"__posix_stdio_init"}
	if !runtime || opts.noStartFiles {
		forceSyms = nil
	}
	for _, forceSym := range forceSyms {
		for ai := range archives {
			mi, ok := archives[ai].symMap[forceSym]
			if !ok || archives[ai].used[mi] {
				continue
			}
			archives[ai].used[mi] = true
			m := archives[ai].members[mi]
			pulled, err := loadObjFromBytes(m.name, m.data)
			if err != nil {
				return fmt.Errorf("link: archive member %s: %w", m.name, err)
			}
			pulled.fromArchive, pulled.archive = true, archives[ai].path
			objs = append(objs, pulled)
		}
	}

	// Repeatedly scan undefined symbols in already-loaded objects; pull in any
	// archive member that defines one.  Repeat until stable.
	defined := make(map[string]bool)
	addDefs := func(obj *objFile) {
		for _, sym := range obj.syms {
			// A weak def in a user object PREVENTS pulling an archive
			// member with a strong def of the same name (see isLinkableDef).
			if isLinkableDef(sym) {
				defined[sym.name] = true
			}
		}
	}
	for _, obj := range objs {
		addDefs(obj)
	}
	for {
		added := false
		// pull loads the first unused archive member that defines name.
		pull := func(name string) error {
			for ai := range archives {
				mi, ok := archives[ai].symMap[name]
				if !ok || archives[ai].used[mi] {
					continue
				}
				archives[ai].used[mi] = true
				m := archives[ai].members[mi]
				pulled, err := loadObjFromBytes(m.name, m.data)
				if err != nil {
					return fmt.Errorf("link: archive member %s: %w", m.name, err)
				}
				pulled.fromArchive, pulled.archive = true, archives[ai].path
				objs = append(objs, pulled)
				// At once, so that nothing it defines is pulled a second time.
				addDefs(pulled)
				added = true
				if opts.verbose {
					fmt.Fprintf(os.Stderr, "linker: pulled %s for %s\n", m.name, name)
				}
				break
			}
			return nil
		}
		for _, obj := range objs {
			for _, sym := range obj.syms {
				if !isUndefRef(sym) || defined[sym.name] {
					continue
				}
				// Per the gABI a weak reference does not pull archive members. The
				// default mode does pull for one, as it did when gaston's objects
				// recorded every undefined reference as strong.
				if opts.musl && sym.binding == elf.STB_WEAK {
					continue
				}
				// Undefined symbol — search archives; first resolver wins.
				if err := pull(sym.name); err != nil {
					return err
				}
			}
		}
		// _start calls exit, which no user object need reference.
		if runtime && !opts.noStartFiles && !defined["exit"] {
			if err := pull("exit"); err != nil {
				return err
			}
		}
		if !runtime {
			if !defined[muslEntry] && (!opts.noStartFiles || defined[muslStartC]) {
				if err := pull(muslEntry); err != nil {
					return err
				}
			}
			for _, p := range selectMuslPrims(objs, !opts.noStartFiles) {
				for _, ref := range p.refs {
					if defined[ref] {
						continue
					}
					if err := pull(ref); err != nil {
						return err
					}
				}
			}
		}
		if !added {
			break
		}
	}

	for _, obj := range objs {
		if len(obj.unsupported) > 0 {
			return fmt.Errorf("linker: %s: unsupported: %s", obj.path, strings.Join(obj.unsupported, ", "))
		}
	}

	if runtime {
		if err := checkExitFini(objs); err != nil {
			return err
		}
	}

	// ── emit runtime helper code ───────────────────────────────────────────
	var cb *codeBuilder
	var prims []muslPrim
	setEnviron := runtime && environWanted(objs)
	// The out-of-line atomic operations and their flag (lseatomics.go).
	lseHelpers := selectLSEPrims(objs)
	lseFlag := lseFlagWanted(objs, lseHelpers)
	if !runtime {
		prims = selectMuslPrims(objs, !opts.noStartFiles)
		if lseFlag {
			prims = withLSEInit(prims)
		}
		cb = emitMuslPrims(prims)
	} else {
		cb = emitPicolibcRuntime(hasThreadLocals(objs), lseFlag, setEnviron)
		for _, p := range selectFenvPrims(objs) {
			cb.defineLabel(p.name)
			p.emit(cb)
		}
	}
	// And the routine that makes written instructions runnable (clearcache.go).
	for _, p := range slices.Concat(lseHelpers, selectCachePrims(objs), selectQuadPrims(objs)) {
		cb.defineLabel(p.name)
		for _, alias := range p.aliases {
			cb.defineLabel(alias)
		}
		p.emit(cb)
	}

	// So far the code is the linker's own: its labels are symbols of the output.
	ownRoutines := cb.routines()

	// Header: 64 bytes ELF + 4 × 56 bytes phdrs = 288 = 0x120, and one more
	// phdr for a TLS segment. The first PT_LOAD covers them: the C library
	// reads the program headers through AT_PHDR.
	lnkPhdrs := 4
	useTLS := hasThreadLocals(objs)
	if useTLS {
		lnkPhdrs++
	}
	lnkHdrEnd := uint64(64 + lnkPhdrs*56)
	lnkCodeBase := linkerLoadBase + lnkHdrEnd

	// ── compute layout for merged sections ───────────────────────────────
	// maxAlign is the strictest alignment of any piece; the base of each
	// segment is aligned to it, so offsets within a segment can be aligned.
	maxAlign := pageSize
	for _, obj := range objs {
		// Alignment is a property of the address, and the code does not
		// start on a page boundary.
		for (lnkCodeBase+uint64(len(cb.instrs))*4)%max(obj.textAlign, 4) != 0 {
			cb.instrs = append(cb.instrs, encNOP())
		}
		obj.textBaseWord = len(cb.instrs)
		text := padText(obj.textData, 4)
		for i := 0; i < len(text); i += 4 {
			cb.instrs = append(cb.instrs, binary.LittleEndian.Uint32(text[i:]))
		}
	}

	// Room for the veneers of erratum.go. No relocation makes a sequence that
	// is not there before it is applied.
	veneers := len(cb.instrs)
	if opts.a53 != a53Off {
		sites := erratumSites(cb.instrs, lnkCodeBase, objs)
		cb.instrs = append(cb.instrs, make([]uint32, veneerWords*len(sites))...)
	}

	var totalRodata, totalData, totalBss uint64
	for _, obj := range objs {
		maxAlign = max(maxAlign, obj.rodataAlign, obj.dataAlign, obj.bssAlign)
		// 16 is the largest alignment of any C type.
		obj.rodataOff = alignUp64(totalRodata, max(obj.rodataAlign, 16))
		totalRodata = obj.rodataOff + uint64(len(obj.rodataData))
		obj.dataOff = alignUp64(totalData, max(obj.dataAlign, 16))
		totalData = obj.dataOff + uint64(len(obj.dataData))
		obj.bssOff = alignUp64(totalBss, max(obj.bssAlign, 16))
		totalBss = obj.bssOff + obj.bssSize
	}
	chunkGroups, totalRodata, totalData := layoutChunks(objs, totalRodata, totalData)
	for _, g := range chunkGroups {
		for _, ch := range g.chunks {
			maxAlign = max(maxAlign, ch.align)
		}
	}
	tls := layoutTLS(objs, totalData)
	maxAlign = max(maxAlign, tls.align)
	if useTLS {
		totalData = tls.start + tls.fileSize
		if !opts.musl {
			totalData = tls.start + tls.memSize // used in place, see emitPicolibcRuntime
		}
	}

	// ── merge and allocate COMMON (tentative) symbols ─────────────────────
	// Classic COMMON semantics among LOADED objects: a real section
	// definition wins over any tentative one regardless of load order;
	// multiple tentative definitions merge into one BSS slot of the MAX size
	// and MAX alignment. Two real definitions of one global are an error,
	// except between a user object and an archive member. Note: archive members are only loaded on demand —
	// a tentative def in an earlier member can satisfy a reference so a
	// later member's real def is never pulled (GNU ld behaves the same).
	//
	// WEAK DEFINITIONS (STB_WEAK): Per ELF gABI, precedence is:
	// strong (STB_GLOBAL def) > COMMON > weak (STB_WEAK def).
	// Among multiple weak defs with no higher-precedence def: first in link
	// order wins, no error. Strong+weak same name: no duplicate error, strong
	// wins. ALL references resolve to the single chosen winner.
	commons := make(map[string]commonInfo)
	realDef := make(map[string]*objFile) // name → defining object
	weakDef := make(map[string]*objFile) // name → first STB_WEAK def in link order
	for _, obj := range objs {
		for _, sym := range obj.syms {
			if sym.name == "" {
				continue
			}
			// Handle strong (STB_GLOBAL) definitions.
			if sym.binding == elf.STB_GLOBAL {
				switch sym.secName {
				case ".text", ".rodata", ".data", ".bss", absSection:
					if prev, dup := realDef[sym.name]; dup {
						if opts.musl || prev.fromArchive == obj.fromArchive {
							return fmt.Errorf("linker: duplicate definition of '%s' (in %s and %s)",
								sym.name, prev.path, obj.path)
						}
						// A user object's definition beats an archive member's
						// that came in for another name.
						winner := obj
						if obj.fromArchive {
							winner = prev
						}
						fmt.Fprintf(os.Stderr, "linker: warning: duplicate definition of '%s' (%s and %s); using %s\n",
							sym.name, prev.path, obj.path, winner.path)
						realDef[sym.name] = winner
						continue
					}
					realDef[sym.name] = obj
				case "COMMON":
					ci := commons[sym.name]
					if sym.size > ci.size {
						ci.size = sym.size
					}
					// ELF convention: st_value of a COMMON = alignment.
					ci.align = max(ci.align, sym.value, 1)
					commons[sym.name] = ci
				}
			} else if sym.binding == elf.STB_WEAK {
				// Weak defs do NOT enter realDef (no duplicate error involvement),
				// and they do NOT suppress COMMONs. First weak def per name in
				// link order is the candidate winner; precedence suppression
				// happens after the scan.
				switch sym.secName {
				case ".text", ".rodata", ".data", ".bss", absSection:
					if _, already := weakDef[sym.name]; !already {
						weakDef[sym.name] = obj
					}
				}
			}
		}
	}
	// A real definition anywhere supersedes the tentative ones.
	for name := range commons {
		if _, ok := realDef[name]; ok {
			delete(commons, name)
		}
	}

	// Weak definitions are suppressed (lose) when a real definition or a COMMON
	// of the same name exists. Precedence: strong > COMMON > weak.
	for name := range weakDef {
		if _, hasStrong := realDef[name]; hasStrong {
			delete(weakDef, name)
		} else if _, hasCommon := commons[name]; hasCommon {
			delete(weakDef, name)
		}
	}
	// Allocate surviving COMMONs at the end of merged BSS, in sorted order
	// for determinism. Must happen before sbrkCurBrkVA is computed so the
	// heap break lands after this storage.
	commonNames := make([]string, 0, len(commons))
	for name := range commons {
		commonNames = append(commonNames, name)
	}
	sort.Strings(commonNames)
	commonOff := make(map[string]uint64, len(commons))
	for _, name := range commonNames {
		ci := commons[name]
		maxAlign = max(maxAlign, ci.align)
		totalBss = alignUp64(totalBss, ci.align)
		commonOff[name] = totalBss
		totalBss += ci.size
	}

	// ── compute virtual addresses ─────────────────────────────────────────
	totalCodeBytes := uint64(len(cb.instrs)) * 4
	rodataBase := alignUp64(lnkCodeBase+totalCodeBytes, maxAlign)
	dataBase := alignUp64(rodataBase+totalRodata, maxAlign)
	bssBase := alignUp64(dataBase+totalData, maxAlign)
	// Every address in the TLS segment minus threadPointer is an offset from
	// the thread pointer.
	threadPointer := dataBase + tls.start - tpOffset(dataBase+tls.start, tls.align)

	// The runtime's code precedes that of the objects, which the linker has
	// only as bytes, so every addrRef is the runtime's.
	addrs := map[string]uint64{}
	if runtime {
		// sbrk's current-break pointer sits at the end of BSS.
		addrs[sbrkGlobalName] = bssBase + totalBss
		totalBss += 8
		addrs[tpGlobalName] = threadPointer
		arrayBounds(addrs, chunkGroups, rodataBase, dataBase)
	}
	if lseFlag {
		addrs[lseFlagName] = bssBase + totalBss
		totalBss++
	}

	const addressSpace = 1 << 47
	if end := bssBase + totalBss; end >= addressSpace {
		return fmt.Errorf("linker: the program needs %d bytes of memory", end)
	}

	// ── build global symbol table (name → VA) ─────────────────────────────
	symVA := make(map[string]uint64)
	threadDef := make(map[string]bool) // names whose definition is thread-local

	// Built-in helper labels.
	for name, wordIdx := range cb.labels {
		symVA[name] = lnkCodeBase + uint64(wordIdx)*4
	}

	// User function and variable symbols from all .o files. For duplicated
	// names, realDef records the winning object — only its definition enters
	// symVA, so link order cannot silently change which copy wins.
	// For weak defs, only the surviving weak defs (those in weakDef after
	// precedence suppression) enter symVA.
	for _, obj := range objs {
		for _, sym := range obj.syms {
			if sym.name == "" {
				continue
			}
			if sym.binding == elf.STB_GLOBAL {
				if w, ok := realDef[sym.name]; ok && w != obj {
					continue // a different object owns this name
				}
				if va, ok := sectionVA(obj, sym, lnkCodeBase, rodataBase, dataBase, bssBase); ok {
					symVA[sym.name] = va
					threadDef[sym.name] = sym.chunk != nil && sym.chunk.tls
				}
			} else if sym.binding == elf.STB_WEAK {
				// Include only the winning weak def: the one recorded in weakDef
				// with no realDef or common of that name (already deleted above if
				// either exists).
				if w, ok := weakDef[sym.name]; ok && w == obj {
					if va, ok := sectionVA(obj, sym, lnkCodeBase, rodataBase, dataBase, bssBase); ok {
						symVA[sym.name] = va
						threadDef[sym.name] = sym.chunk != nil && sym.chunk.tls
					}
				}
			}
		}
	}

	// Merged COMMON symbols live at the end of BSS. (commonOff only holds
	// names with no real definition, so this never shadows one.)
	for name, off := range commonOff {
		symVA[name] = bssBase + off
	}

	// The flag of the atomic helpers is the linker's own, or else the one an
	// object defines.
	if lseFlag {
		symVA[lseFlagName] = addrs[lseFlagName]
	} else if va, ok := symVA[lseFlagName]; ok {
		addrs[lseFlagName] = va
	}
	if setEnviron {
		addrs["environ"] = symVA["environ"]
	}
	if err := cb.resolveAddrs(lnkCodeBase, addrs); err != nil {
		return fmt.Errorf("linker: runtime: %w", err)
	}

	// Section boundary symbols, for programs that refer to one and do not
	// define it.
	for _, obj := range objs {
		for _, sym := range obj.syms {
			if _, ok := symVA[sym.name]; ok || !isUndefRef(sym) {
				continue
			}
			if off, readOnly, ok := boundaryOffset(sym.name, chunkGroups); ok {
				symVA[sym.name] = dataBase + off
				if readOnly {
					symVA[sym.name] = rodataBase + off
				}
			}
		}
	}

	// undefRefs collects unresolved strong references, as
	// "'name' (referenced by file)"; any entry fails the link.
	undefRefs := make(map[string]bool)

	if !runtime {
		// Let applyFixups resolve the routines' branches to C functions.
		for _, p := range prims {
			for _, ref := range p.refs {
				va, ok := symVA[ref]
				if !ok {
					return fmt.Errorf("linker: undefined symbol '%s' (referenced by linker-emitted '%s')", ref, p.name)
				}
				cb.labels[ref] = int((va - lnkCodeBase) / 4)
			}
		}
	} else {
		// Add main and __posix_stdio_init labels to cb.labels so applyFixups() can
		// resolve _start's BL instructions to archive-defined functions.
		if va, ok := symVA["main"]; ok {
			wordIdx := int((va - lnkCodeBase) / 4)
			cb.labels["main"] = wordIdx
		} else if opts.noStartFiles {
			cb.labels["main"] = cb.labels["_exit"] // for the unused _start
		} else {
			return fmt.Errorf("linker: undefined symbol 'main' (no main function)")
		}
		// Without an exit function, _start ends the process itself, after
		// the destructors.
		if va, ok := symVA["exit"]; ok {
			cb.labels["exit"] = int((va - lnkCodeBase) / 4)
		} else {
			cb.labels["exit"] = cb.labels[noExit]
		}
		if va, ok := symVA["__posix_stdio_init"]; ok {
			wordIdx := int((va - lnkCodeBase) / 4)
			cb.labels["__posix_stdio_init"] = wordIdx
		} else {
			cb.labels["__posix_stdio_init"] = cb.labels[noStdioInit]
		}
	}

	// Resolve internal branch fixups (helper code internal labels).
	if err := cb.applyFixups(); err != nil {
		return fmt.Errorf("linker: fixups: %w", err)
	}

	// ── assemble merged rodata / data ────────────────────────────────────
	rodataBytes := make([]byte, totalRodata)
	dataBytes := make([]byte, totalData)
	for _, obj := range objs {
		copy(rodataBytes[obj.rodataOff:], obj.rodataData)
		copy(dataBytes[obj.dataOff:], obj.dataData)
		for _, ch := range obj.chunks {
			if !ch.zero { // .tbss may lie behind the end of the data
				merged, _ := ch.merged(rodataBytes, dataBytes, rodataBase, dataBase)
				copy(merged[ch.off:], ch.data)
			}
		}
	}

	// ── apply relocations ─────────────────────────────────────────────────
	// symAddr is the address of symbol i of obj, and false if it has none.
	symAddr := func(obj *objFile, i int) (uint64, bool) {
		sym := obj.syms[i]
		va, ok := sectionVA(obj, sym, lnkCodeBase, rodataBase, dataBase, bssBase)
		if !ok && sym.binding != elf.STB_LOCAL && sym.name != "" {
			// Undefined, or a tentative definition, which resolves to the
			// merged BSS slot or a real definition elsewhere. A local symbol
			// must not alias a global.
			va, ok = symVA[sym.name]
		}
		return weakInterposedVA(obj, sym, weakDef, symVA, va), ok
	}
	for _, obj := range objs {
		// Per-file symbol addresses (includes locals for ABS64 of str lits).
		fileSymVA := make([]uint64, len(obj.syms))
		fileSymOK := make([]bool, len(obj.syms))
		for i := range obj.syms {
			fileSymVA[i], fileSymOK[i] = symAddr(obj, i)
		}
		// resolve returns the address of the symbol a relocation refers to, and
		// false if it has none, which it records for a strong reference.
		resolve := func(rela lnkRela, section string) (uint64, bool, error) {
			if rela.symIdx >= uint32(len(obj.syms)) {
				return 0, false, fmt.Errorf("linker: %s: relocation in .rela%s against symbol %d of %d", obj.path, section, rela.symIdx, len(obj.syms))
			}
			if rela.symIdx == 0 {
				return 0, true, nil // no symbol: the addend is the address
			}
			sym := obj.syms[rela.symIdx]
			if !fileSymOK[rela.symIdx] {
				if sym.dropped != "" {
					return 0, false, fmt.Errorf("linker: %s: relocation in .rela%s against '%s' in section %s, which is not linked", obj.path, section, sym.name, sym.dropped)
				}
				if sym.binding != elf.STB_WEAK {
					undefRefs[fmt.Sprintf("'%s' (referenced by %s)", sym.name, obj.path)] = true
				}
				return 0, false, nil
			}
			isThread := threadDef[sym.name]
			if sym.binding == elf.STB_LOCAL {
				isThread = sym.chunk != nil && sym.chunk.tls
			}
			if isTPRel(rela.rtype) != isThread {
				return 0, false, fmt.Errorf("linker: %s: '%s' is thread-local in one file and not in another", obj.path, sym.name)
			}
			return fileSymVA[rela.symIdx], true, nil
		}
		// unknown is the error for a relocation of a type that is not applied.
		unknown := func(rela lnkRela, section string) error {
			name := "?"
			if rela.symIdx < uint32(len(obj.syms)) {
				name = obj.syms[rela.symIdx].describe()
			}
			return fmt.Errorf("linker: %s: unsupported relocation type %s against %s in .rela%s", obj.path, relocName(rela.rtype), name, section)
		}

		for _, rela := range obj.relas {
			wordIdx := obj.textBaseWord + int(rela.offset/4)
			width := uint64(4)
			if rela.rtype == rAArch64Abs64 {
				width = 8
			} else if !isInsnReloc(rela.rtype) {
				return unknown(rela, ".text")
			}
			if n := uint64(len(obj.textData)); rela.offset%4 != 0 || rela.offset > n || n-rela.offset < width {
				return fmt.Errorf("linker: %s: relocation at offset %d of .text, which has %d bytes", obj.path, rela.offset, n)
			}
			va, ok, err := resolve(rela, ".text")
			if err != nil {
				return err
			}
			place := lnkCodeBase + uint64(wordIdx)*4
			target := va + uint64(rela.addend)
			switch {
			case rela.rtype == rAArch64Abs64:
				// A 64-bit absolute address in a literal pool (2 uint32 words).
				cb.instrs[wordIdx] = uint32(target)
				cb.instrs[wordIdx+1] = uint32(target >> 32)
				continue
			case ok && isTPRel(rela.rtype):
				target -= threadPointer
			case ok:
			// An undefined weak symbol has the address 0, and the offset 0 from the
			// thread pointer. A branch to it goes to the next instruction.
			case rela.rtype == rAArch64Call26 || rela.rtype == rAArch64Jump26:
				cb.instrs[wordIdx] = encNOP()
				continue
			case rela.rtype == rAArch64CondBr19 || rela.rtype == rAArch64TstBr14:
				target = place + 4
			case isTPRel(rela.rtype):
				target = 0
			}
			if cb.instrs[wordIdx], err = relocInsn(cb.instrs[wordIdx], rela.rtype, place, target); err != nil {
				return fmt.Errorf("linker: %s: %s at offset %d of .text: %w", obj.path, obj.syms[rela.symIdx].describe(), rela.offset, err)
			}
		}

		// patchData applies the relocations of a data section of size bytes
		// that starts at off in merged, which is linked at base.
		patchData := func(section string, relas []lnkRela, merged []byte, base, off, size uint64) error {
			for _, rela := range relas {
				width := uint64(8)
				switch rela.rtype {
				case rAArch64Abs64:
				case rAArch64Prel32:
					width = 4
				default:
					return unknown(rela, section)
				}
				if rela.offset > size || size-rela.offset < width {
					return fmt.Errorf("linker: %s: relocation at offset %d of %s, which has %d bytes", obj.path, rela.offset, section, size)
				}
				va, _, err := resolve(rela, section)
				if err != nil {
					return err
				}
				at := off + rela.offset
				value := va + uint64(rela.addend)
				if rela.rtype == rAArch64Abs64 {
					binary.LittleEndian.PutUint64(merged[at:], value)
					continue
				}
				value -= base + at
				if d := int64(value); d < math.MinInt32 || d > math.MaxUint32 {
					return fmt.Errorf("linker: %s: %s in %s is out of range (%d bytes)", obj.path, obj.syms[rela.symIdx].describe(), section, d)
				}
				binary.LittleEndian.PutUint32(merged[at:], uint32(value))
			}
			return nil
		}
		if err := patchData(".rodata", obj.rodataRelas, rodataBytes, rodataBase, obj.rodataOff, uint64(len(obj.rodataData))); err != nil {
			return err
		}
		if err := patchData(".data", obj.dataRelas, dataBytes, dataBase, obj.dataOff, uint64(len(obj.dataData))); err != nil {
			return err
		}
		for _, ch := range obj.chunks {
			merged, base := ch.merged(rodataBytes, dataBytes, rodataBase, dataBase)
			if err := patchData(ch.section, ch.relas, merged, base, ch.off, uint64(len(ch.data))); err != nil {
				return err
			}
		}
	}
	if len(undefRefs) > 0 {
		list := make([]string, 0, len(undefRefs))
		for ref := range undefRefs {
			list = append(list, ref)
		}
		sort.Strings(list)
		return fmt.Errorf("linker: undefined symbols:\n  %s", strings.Join(list, "\n  "))
	}

	if opts.a53 != a53Off {
		var err error
		if cb.instrs, err = fixErratum843419(cb.instrs, lnkCodeBase, objs, veneers, opts.a53); err != nil {
			return fmt.Errorf("linker: %w", err)
		}
		totalCodeBytes = uint64(len(cb.instrs)) * 4
	}

	if opts.mapFile != "" {
		if err := writeLinkMap(opts.mapFile, objs, symVA, realDef, weakDef); err != nil {
			return err
		}
	}

	// ── write ET_EXEC ELF ─────────────────────────────────────────────────
	codeFileSz := lnkHdrEnd + totalCodeBytes
	rodataFileOff := nextPage(lnkHdrEnd + totalCodeBytes)
	rodataFileSz := totalRodata

	dataFileOff := nextPage(rodataFileOff + totalRodata)
	dataFileSz := totalData

	// The section headers follow the data (execsections.go).
	layout := execLayout{
		codeBase: lnkCodeBase, codeOff: lnkHdrEnd, codeSize: totalCodeBytes,
		rodataBase: rodataBase, rodataOff: rodataFileOff, rodataSize: totalRodata,
		dataBase: dataBase, dataOff: dataFileOff, dataSize: totalData,
		bssBase: bssBase, bssSize: totalBss,
		tls: useTLS, tlsStart: tls.start, tlsFile: tls.fileSize, tlsMem: tls.memSize,
		tlsAlign: tls.align, tlsInPlace: !opts.musl,
	}
	var symbols *outSymtab
	if opts.keepSyms != symNone {
		va := func(obj *objFile, sym lnkSym) (uint64, bool) {
			return sectionVA(obj, sym, lnkCodeBase, rodataBase, dataBase, bssBase)
		}
		symbols = &outSymtab{
			syms:     staticSymbols(objs, ownRoutines, lnkCodeBase, symVA, realDef, weakDef, commons, va, opts.keepSyms),
			tlsStart: dataBase + tls.start,
		}
	}
	var debug []*outDebug
	if !opts.noDebug {
		if debug, result = joinDebug(objs, symAddr); result != nil {
			return result
		}
	}
	shTable, shoff, shnum, shstrndx := sectionTable(layout.sections(), debug, symbols, dataFileOff+totalData)

	entryVA := uint64(0)
	if idx, ok := cb.labels["_start"]; ok && !(opts.noStartFiles && runtime) {
		entryVA = lnkCodeBase + uint64(idx)*4
	} else {
		entryVA = symVA[muslEntry] // an input object defines its own _start
	}
	if entryVA == 0 {
		return fmt.Errorf("linker: undefined symbol '_start' (the entry point)")
	}

	out, err := os.OpenFile(outpath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		return fmt.Errorf("linker: %w", err)
	}
	defer func() {
		if err := out.Close(); err != nil && result == nil {
			result = fmt.Errorf("linker: write: %w", err)
		}
	}()

	write := func(v interface{}) {
		if err != nil {
			return
		}
		err = binary.Write(out, binary.LittleEndian, v)
	}
	writeB := func(b []byte) {
		if err != nil || len(b) == 0 {
			return
		}
		_, err = out.Write(b)
	}
	pad := func(n uint64) {
		if n > 0 {
			writeB(make([]byte, n))
		}
	}

	// ELF header.
	var ident [elf.EI_NIDENT]byte
	copy(ident[:], elf.ELFMAG)
	ident[elf.EI_CLASS] = byte(elf.ELFCLASS64)
	ident[elf.EI_DATA] = byte(elf.ELFDATA2LSB)
	ident[elf.EI_VERSION] = byte(elf.EV_CURRENT)
	ident[elf.EI_OSABI] = byte(elf.ELFOSABI_NONE)
	write(elf.Header64{
		Ident:     ident,
		Type:      uint16(elf.ET_EXEC),
		Machine:   uint16(elf.EM_AARCH64),
		Version:   uint32(elf.EV_CURRENT),
		Entry:     entryVA,
		Phoff:     64,
		Shoff:     shoff,
		Ehsize:    64,
		Phentsize: 56,
		Phnum:     uint16(lnkPhdrs),
		Shentsize: 64,
		Shnum:     shnum,
		Shstrndx:  shstrndx,
	})

	if useTLS {
		write(elf.Prog64{
			Type:   uint32(elf.PT_TLS),
			Flags:  uint32(elf.PF_R),
			Off:    dataFileOff + tls.start,
			Vaddr:  dataBase + tls.start,
			Paddr:  dataBase + tls.start,
			Filesz: tls.fileSize,
			Memsz:  tls.memSize,
			Align:  tls.align,
		})
	}

	// PT_LOAD — code (RX).
	write(elf.Prog64{
		Type:   uint32(elf.PT_LOAD),
		Flags:  uint32(elf.PF_R | elf.PF_X),
		Off:    0,
		Vaddr:  linkerLoadBase,
		Paddr:  linkerLoadBase,
		Filesz: codeFileSz,
		Memsz:  codeFileSz,
		Align:  pageSize,
	})
	// PT_LOAD — rodata (R).
	write(elf.Prog64{
		Type:   uint32(elf.PT_LOAD),
		Flags:  uint32(elf.PF_R),
		Off:    rodataFileOff,
		Vaddr:  rodataBase,
		Paddr:  rodataBase,
		Filesz: rodataFileSz,
		Memsz:  rodataFileSz,
		Align:  pageSize,
	})
	// PT_LOAD — data (RW), and behind it the memory that starts as zeros. They
	// are one segment, as every linker makes them: valgrind waits for as many
	// writable mappings of the file as it has writable segments before it
	// reads the symbols, and a segment with nothing in the file is never one.
	dataMemSz := dataFileSz
	if totalBss > 0 {
		dataMemSz = bssBase + totalBss - dataBase
	}
	write(elf.Prog64{
		Type:   uint32(elf.PT_LOAD),
		Flags:  uint32(elf.PF_R | elf.PF_W),
		Off:    dataFileOff,
		Vaddr:  dataBase,
		Paddr:  dataBase,
		Filesz: dataFileSz,
		Memsz:  dataMemSz,
		Align:  pageSize,
	})

	// PT_GNU_STACK: the stack is executable only if an object asks for that.
	// One without .note.GNU-stack asks for nothing, as with GNU ld on AArch64.
	write(elf.Prog64{Type: uint32(elf.PT_GNU_STACK), Flags: uint32(opts.stackFlags(objs)), Align: 16})

	// Code section (helper + user).
	write(cb.instrs)

	// Rodata.
	codeEnd := lnkHdrEnd + totalCodeBytes
	pad(rodataFileOff - codeEnd)
	writeB(rodataBytes)

	// Data.
	dataEnd := rodataFileOff + totalRodata
	pad(dataFileOff - dataEnd)
	writeB(dataBytes)
	writeB(shTable)

	if err != nil {
		return fmt.Errorf("linker: write: %w", err)
	}
	return nil
}
