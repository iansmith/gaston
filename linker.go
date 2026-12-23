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
//  5. Apply relocations (ABS64 and CALL26).
//  6. Write the final ET_EXEC ELF.
package main

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"os"
	"sort"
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
	path       string
	textData   []byte // raw .text bytes (pool + code)
	rodataData []byte // raw .rodata bytes
	dataData   []byte // raw .data bytes
	bssSize    uint64 // .bss size in bytes (SHT_NOBITS has no data)
	syms       []lnkSym
	relas      []lnkRela // .rela.text entries
	dataRelas  []lnkRela // .rela.data entries
	chunks     []*dataChunk

	// Alignments the sections ask for (sh_addralign), 0 if there is no section.
	textAlign, rodataAlign, dataAlign, bssAlign uint64

	// unsupported describes parts of the file the linker does not handle and
	// the program may need. Any entry fails a musl link.
	unsupported []string

	// Set during layout:
	textBaseWord int    // word offset of this file's .text in the merged codeBuilder
	rodataOff    uint64 // byte offset within merged rodata
	dataOff      uint64 // byte offset within merged data
	bssOff       uint64 // byte offset within merged bss

	// fromArchive marks lazily-pulled archive members. Duplicate strong
	// definitions are a hard error between explicit user objects, but only a
	// warning (last definition wins, matching historical behavior) when an
	// archive member is involved — shipped archives legitimately contain
	// duplicates (e.g. __isnand in both mathbuiltins and libm).
	fromArchive bool
}

// lnkSym is one symbol table entry (simplified).
type lnkSym struct {
	name    string
	value   uint64 // byte offset within section (or 0 for SHN_UNDEF)
	size    uint64
	secName string     // ".text", ".rodata", ".data", ".bss", or "" for undef
	chunk   *dataChunk // set for a symbol of a custom data section; secName is ".data"
	binding elf.SymBind
	typ     elf.SymType
}

// lnkRela is one RELA record for .rela.text.
type lnkRela struct {
	offset uint64 // byte offset within this file's .text
	symIdx uint32 // index into this file's syms slice
	rtype  uint32 // R_AARCH64_ABS64 or R_AARCH64_CALL26
	addend int64
}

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
// ok=false for any other section (COMMON, undefined).
func sectionVA(obj *objFile, sym lnkSym, codeBase, rodataBase, dataBase, bssBase uint64) (uint64, bool) {
	if sym.chunk != nil {
		return dataBase + sym.chunk.off + sym.value, true
	}
	switch sym.secName {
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
	f, err := elf.Open(path)
	if err != nil {
		return nil, fmt.Errorf("linker: open %s: %w", path, err)
	}
	defer f.Close()
	return parseObjELF(path, f)
}

// loadObjFromBytes parses an ET_REL object from an in-memory byte slice
// (used when extracting members from an ar archive).
func loadObjFromBytes(name string, data []byte) (*objFile, error) {
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("linker: parse %s: %w", name, err)
	}
	defer f.Close()
	return parseObjELF(name, f)
}

// parseObjELF extracts sections, symbols, and relocations from an open ELF file.
func parseObjELF(path string, f *elf.File) (*objFile, error) {
	if f.Type != elf.ET_REL {
		return nil, fmt.Errorf("linker: %s is not an ET_REL object file", path)
	}

	obj := &objFile{path: path}
	var err error

	// Read section data.
	readSec := func(name string) ([]byte, error) {
		sec := f.Section(name)
		if sec == nil {
			return nil, nil
		}
		if sec.Type == elf.SHT_NOBITS {
			return nil, nil // BSS: no file data
		}
		return sec.Data()
	}

	if obj.textData, err = readSec(".text"); err != nil {
		return nil, fmt.Errorf("linker: %s .text: %w", path, err)
	}
	if obj.rodataData, err = readSec(".rodata"); err != nil {
		return nil, fmt.Errorf("linker: %s .rodata: %w", path, err)
	}
	if obj.dataData, err = readSec(".data"); err != nil {
		return nil, fmt.Errorf("linker: %s .data: %w", path, err)
	}
	if sec := f.Section(".bss"); sec != nil {
		obj.bssSize = sec.Size
	}
	for _, sec := range f.Sections {
		switch sec.Name {
		case ".text":
			obj.textAlign = max(obj.textAlign, sec.Addralign)
		case ".rodata":
			obj.rodataAlign = max(obj.rodataAlign, sec.Addralign)
		case ".data":
			obj.dataAlign = max(obj.dataAlign, sec.Addralign)
		case ".bss":
			obj.bssAlign = max(obj.bssAlign, sec.Addralign)
		}
	}

	// Build section name → index map for symbol resolution.
	secNames := make([]string, len(f.Sections))
	for i, sec := range f.Sections {
		secNames[i] = sec.Name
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
	for i, sec := range f.Sections {
		switch sec.Name {
		case "", ".text", ".rodata", ".data", ".bss":
			continue
		}
		if sec.Flags&elf.SHF_ALLOC == 0 || sec.Type == elf.SHT_NOTE {
			continue
		}
		switch sec.Type {
		case elf.SHT_PROGBITS, elf.SHT_NOBITS, elf.SHT_INIT_ARRAY, elf.SHT_FINI_ARRAY, elf.SHT_PREINIT_ARRAY:
		default:
			obj.unsupported = append(obj.unsupported, fmt.Sprintf("section %s of type %v", sec.Name, sec.Type))
			continue
		}
		switch {
		case sec.Flags&elf.SHF_EXECINSTR != 0:
			obj.textAlign = max(obj.textAlign, sec.Addralign)
			obj.textData = padText(obj.textData, max(sec.Addralign, 4))
			off := uint64(len(obj.textData))
			if sec.Type == elf.SHT_PROGBITS {
				d, err2 := sec.Data()
				if err2 != nil {
					return nil, fmt.Errorf("linker: %s %s: %w", path, sec.Name, err2)
				}
				obj.textData = append(obj.textData, d...)
			}
			folds[uint16(i)] = foldInfo{target: ".text", off: off}
		case sec.Type == elf.SHT_NOBITS && sec.Flags&elf.SHF_TLS != 0:
			ch := &dataChunk{section: sec.Name, size: sec.Size, align: max(sec.Addralign, 1), tls: true, zero: true}
			obj.chunks = append(obj.chunks, ch)
			folds[uint16(i)] = foldInfo{target: ".data", chunk: ch}
		case sec.Type == elf.SHT_NOBITS:
			obj.bssAlign = max(obj.bssAlign, sec.Addralign)
			off := alignUp64(obj.bssSize, max(sec.Addralign, 16))
			obj.bssSize = off + sec.Size
			folds[uint16(i)] = foldInfo{target: ".bss", off: off}
		default:
			d, err2 := sec.Data()
			if err2 != nil {
				return nil, fmt.Errorf("linker: %s %s: %w", path, sec.Name, err2)
			}
			ch := &dataChunk{section: sec.Name, data: d, size: sec.Size, align: max(sec.Addralign, 1), tls: sec.Flags&elf.SHF_TLS != 0}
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
		numSyms := len(symData) / 24
		for i := 0; i < numSyms; i++ {
			raw := symData[i*24 : i*24+24]
			nameOff := binary.LittleEndian.Uint32(raw[0:4])
			info := raw[4]
			shndx := binary.LittleEndian.Uint16(raw[6:8])
			value := binary.LittleEndian.Uint64(raw[8:16])
			size := binary.LittleEndian.Uint64(raw[16:24])

			// Extract NUL-terminated name from strtab.
			name := ""
			if int(nameOff) < len(strData) {
				end := int(nameOff)
				for end < len(strData) && strData[end] != 0 {
					end++
				}
				name = string(strData[nameOff:end])
			}

			binding := elf.SymBind(info >> 4)
			typ := elf.SymType(info & 0xF)

			secName := ""
			var chunk *dataChunk
			if shndx == uint16(elf.SHN_UNDEF) {
				secName = ""
			} else if shndx == uint16(elf.SHN_COMMON) {
				// Tentative definition: value = alignment, size = byte size.
				secName = "COMMON"
			} else if fi, ok := folds[shndx]; ok {
				// Symbol in a folded custom section: rebase into the target.
				secName = fi.target
				value += fi.off
				chunk = fi.chunk
			} else if int(shndx) < len(secNames) {
				secName = secNames[shndx]
			}

			obj.syms = append(obj.syms, lnkSym{
				name:    name,
				value:   value,
				size:    size,
				secName: secName,
				chunk:   chunk,
				binding: binding,
				typ:     typ,
			})
		}
	}

	// Relocation sections name the section they patch in sh_info.
	for _, sec := range f.Sections {
		if sec.Type != elf.SHT_RELA && sec.Type != elf.SHT_REL {
			continue
		}
		if int(sec.Info) >= len(f.Sections) || f.Sections[sec.Info].Flags&elf.SHF_ALLOC == 0 {
			continue // debug information and the like
		}
		target := f.Sections[sec.Info].Name
		fi, folded := folds[uint16(sec.Info)]
		if sec.Type == elf.SHT_REL || !folded && target != ".text" && target != ".data" {
			if sec.Size > 0 {
				obj.unsupported = append(obj.unsupported, "relocation section "+sec.Name)
			}
			continue
		}
		relaData, err2 := sec.Data()
		if err2 != nil {
			return nil, fmt.Errorf("linker: %s %s: %w", path, sec.Name, err2)
		}
		relas := make([]lnkRela, 0, len(relaData)/24)
		for ; len(relaData) >= 24; relaData = relaData[24:] {
			info := binary.LittleEndian.Uint64(relaData[8:])
			relas = append(relas, lnkRela{
				offset: fi.off + binary.LittleEndian.Uint64(relaData),
				symIdx: uint32(info >> 32),
				rtype:  uint32(info),
				addend: int64(binary.LittleEndian.Uint64(relaData[16:])),
			})
		}
		switch {
		case fi.chunk != nil:
			fi.chunk.relas = relas
		case target == ".text" || fi.target == ".text":
			obj.relas = append(obj.relas, relas...)
		case target == ".data":
			obj.dataRelas = append(obj.dataRelas, relas...)
		default:
			obj.unsupported = append(obj.unsupported, "relocation section "+sec.Name)
		}
	}

	return obj, nil
}

const noStdioInit = "__no_stdio_init"

// emitPicolibcRuntime emits the runtime that every non-musl link gets: _start,
// sbrk, the POSIX syscall wrappers and setjmp/longjmp.
//
// These programs have a single thread, so its thread-local storage can be the
// template itself, which lies in writable memory. With setTP, _start loads the
// thread pointer that puts it there from the pool entry tpGlobalName.
func emitPicolibcRuntime(setTP bool) *codeBuilder {
	// The helper codeBuilder has one pool entry: sbrk's current-break pointer
	// (sbrk_cur_brk), which lives in BSS.  Its address is patched after layout.
	sbrkSynth := IRGlobal{Name: sbrkGlobalName, Size: 1}
	synth := []IRGlobal{sbrkSynth}
	if setTP {
		synth = append(synth, IRGlobal{Name: tpGlobalName, Size: 8, Align: 8})
	}
	cb := newCodeBuilder(synth, nil, nil, nil)
	gen := &elfGen{
		cb:            cb,
		pendingParams: make([]paramArg, 0, 8),
		isGlobalPtr:   make(map[string]bool),
		funcRetType:   make(map[string]TypeKind),
	}

	// _start: __posix_stdio_init(); exit(main(argc, argv)). At entry SP points
	// at argc, followed by the argv pointers.
	cb.defineLabel("_start")
	if setTP {
		cb.emitLDRglobal(tpGlobalName)
		cb.emit(encMSRTPIDR(regX9))
	}
	cb.emitBL("__posix_stdio_init")
	cb.emit(encLDRuoff(regX0, regSP, 0))
	cb.emit(encADDimm(regX1, regSP, 8))
	cb.emitBL("main")
	cb.emitBL("exit")
	// Stands in for __posix_stdio_init in a link without the archive.
	cb.defineLabel(noStdioInit)
	cb.emit(encRET())

	gen.emitSbrkFn()
	gen.emitPosixSyscalls()
	gen.emitSetjmpFns()
	return cb
}

// link reads the object and archive files at inputpaths, links them, and
// writes ET_EXEC to outpath.  Files ending in ".a" are treated as ar archives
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
	// calling main, sbrk, POSIX wrappers, setjmp). Undefined symbols and
	// unsupported relocations are errors rather than warnings.
	musl bool
}

// linkWithObjs links pre-loaded objects (preObjs) together with objects/archives
// loaded from inputpaths, and writes the final ET_EXEC to outpath.
func linkWithObjs(outpath string, preObjs []*objFile, inputpaths []string) error {
	return linkWithOptions(outpath, preObjs, inputpaths, linkOptions{})
}

// linkWithOptions is linkWithObjs with an explicit link mode.
func linkWithOptions(outpath string, preObjs []*objFile, inputpaths []string, opts linkOptions) error {
	// ── phase 1: load .o files; collect .a archives ────────────────────────
	objs := append([]*objFile(nil), preObjs...)
	type archiveState struct {
		members []arMember
		symMap  map[string]int // symbol name → member index
		used    []bool         // which members have been pulled in
	}
	var archives []archiveState

	for _, p := range inputpaths {
		if strings.HasSuffix(p, ".a") {
			members, symMap, err := archiveRead(p)
			if err != nil {
				return err
			}
			archives = append(archives, archiveState{
				members: members,
				symMap:  symMap,
				used:    make([]bool, len(members)),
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
	forceSyms := []string{"__posix_stdio_init"}
	if opts.musl {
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
			pulled.fromArchive = true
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
				pulled.fromArchive = true
				objs = append(objs, pulled)
				// At once, so that nothing it defines is pulled a second time.
				addDefs(pulled)
				added = true
				fmt.Fprintf(os.Stderr, "linker: pulled %s for %s\n", m.name, name)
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
		if !opts.musl && !defined["exit"] {
			if err := pull("exit"); err != nil {
				return err
			}
		}
		if opts.musl {
			if !defined[muslEntry] {
				if err := pull(muslEntry); err != nil {
					return err
				}
			}
			for _, p := range selectMuslPrims(objs) {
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

	if opts.musl {
		for _, obj := range objs {
			if len(obj.unsupported) > 0 {
				return fmt.Errorf("linker: %s: unsupported: %s", obj.path, strings.Join(obj.unsupported, ", "))
			}
		}
	}

	if !opts.musl {
		for _, obj := range objs {
			for _, ch := range obj.chunks {
				if out, _ := chunkOutput(ch.section); isPointerArray(out) && ch.size > 0 {
					return fmt.Errorf("linker: %s: nothing runs the constructors and destructors in %s without -musl", obj.path, ch.section)
				}
			}
		}
	}

	// ── emit runtime helper code ───────────────────────────────────────────
	var cb *codeBuilder
	var prims []muslPrim
	if opts.musl {
		prims = selectMuslPrims(objs)
		cb = emitMuslPrims(prims)
	} else {
		cb = emitPicolibcRuntime(hasThreadLocals(objs))
	}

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
	chunkGroups, totalData := layoutChunks(objs, totalData)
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
	// and MAX alignment. Two real definitions of one global are an error
	// between user objects, tolerated (with a warning) when an archive
	// member is involved. Note: archive members are only loaded on demand —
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
				case ".text", ".rodata", ".data", ".bss":
					if prev, dup := realDef[sym.name]; dup {
						if opts.musl || !prev.fromArchive && !obj.fromArchive {
							return fmt.Errorf("linker: duplicate definition of '%s' (in %s and %s)",
								sym.name, prev.path, obj.path)
						}
						// Archive member involved: tolerated (shipped archives contain
						// duplicates, e.g. __isnand in mathbuiltins and libm). An
						// explicit user object beats an archive member; between two
						// archive members the last pulled wins (historical behavior).
						winner := obj
						if !prev.fromArchive && obj.fromArchive {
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
					al := sym.value // ELF convention: st_value of a COMMON = alignment
					if al == 0 || al&(al-1) != 0 {
						al = 8 // zero or not a power of two: use default
					}
					if al > ci.align {
						ci.align = al
					}
					commons[sym.name] = ci
				}
			} else if sym.binding == elf.STB_WEAK {
				// Weak defs do NOT enter realDef (no duplicate error involvement),
				// and they do NOT suppress COMMONs. First weak def per name in
				// link order is the candidate winner; precedence suppression
				// happens after the scan.
				switch sym.secName {
				case ".text", ".rodata", ".data", ".bss":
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

	if !opts.musl {
		// sbrk's current-break pointer sits at the end of BSS.
		sbrkCurBrkVA := bssBase + totalBss
		totalBss += 8
		cb.patchPool(map[string]uint64{sbrkGlobalName: sbrkCurBrkVA})
		if useTLS {
			cb.patchPool(map[string]uint64{tpGlobalName: threadPointer})
		}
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

	// Section boundary symbols, for programs that refer to one and do not
	// define it.
	for _, obj := range objs {
		for _, sym := range obj.syms {
			if _, ok := symVA[sym.name]; ok || !isUndefRef(sym) {
				continue
			}
			if off, ok := boundaryOffset(sym.name, chunkGroups); ok {
				symVA[sym.name] = dataBase + off
			}
		}
	}

	// undefRefs collects unresolved strong references in musl mode, as
	// "name (referenced by file)"; any entry fails the link.
	undefRefs := make(map[string]bool)

	if opts.musl {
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
		} else {
			return fmt.Errorf("linker: undefined symbol 'main' (no main function)")
		}
		// Without an exit function, _start ends the process itself.
		if va, ok := symVA["exit"]; ok {
			cb.labels["exit"] = int((va - lnkCodeBase) / 4)
		} else {
			cb.labels["exit"] = cb.labels["_exit"]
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
				copy(dataBytes[ch.off:], ch.data)
			}
		}
	}

	// ── apply relocations ─────────────────────────────────────────────────
	for _, obj := range objs {
		// Per-file symbol addresses (includes locals for ABS64 of str lits).
		fileSymVA := make([]uint64, len(obj.syms))
		for i, sym := range obj.syms {
			va, ok := sectionVA(obj, sym, lnkCodeBase, rodataBase, dataBase, bssBase)
			if !ok && sym.binding == elf.STB_GLOBAL {
				// Undefined, or a tentative definition, which resolves to the
				// merged BSS slot or a real definition elsewhere. Only GLOBAL
				// COMMONs are merged; anything else must not alias a global.
				va = symVA[sym.name]
			}
			fileSymVA[i] = weakInterposedVA(obj, sym, weakDef, symVA, va)
		}
		// resolve returns the address of the symbol a relocation refers to, 0 if
		// it has none, and records an undefined reference.
		resolve := func(rela lnkRela, relaSec string) (uint64, error) {
			if rela.symIdx >= uint32(len(obj.syms)) {
				return 0, fmt.Errorf("linker: %s: relocation in %s against symbol %d of %d", obj.path, relaSec, rela.symIdx, len(obj.syms))
			}
			sym := obj.syms[rela.symIdx]
			va := fileSymVA[rela.symIdx]
			if va == 0 {
				va = symVA[sym.name]
			}
			if va == 0 {
				if opts.musl {
					if sym.binding != elf.STB_WEAK {
						undefRefs[fmt.Sprintf("'%s' (referenced by %s)", sym.name, obj.path)] = true
					}
				} else if sym.name != "" {
					fmt.Fprintf(os.Stderr, "linker: warning: unresolved symbol '%s' (%s) in %s\n", sym.name, relaSec, obj.path)
				}
			}
			isThread := threadDef[sym.name]
			if sym.binding == elf.STB_LOCAL {
				isThread = sym.chunk != nil && sym.chunk.tls
			}
			usesTP := rela.rtype == rAArch64TLSLEAddHi12 || rela.rtype == rAArch64TLSLEAddLo12NC
			if va != 0 && usesTP != isThread {
				return 0, fmt.Errorf("linker: %s: '%s' is thread-local in one file and not in another", obj.path, sym.name)
			}
			return va, nil
		}

		for _, rela := range obj.relas {
			wordIdx := obj.textBaseWord + int(rela.offset/4)
			va, err := resolve(rela, "rela.text")
			if err != nil {
				return err
			}
			switch rela.rtype {
			case rAArch64TLSLEAddHi12, rAArch64TLSLEAddLo12NC:
				var offset uint64 // that of an undefined symbol is 0
				if va != 0 {
					offset = va + uint64(rela.addend) - threadPointer
				}
				if cb.instrs[wordIdx], err = patchTPRel(cb.instrs[wordIdx], rela.rtype, offset); err != nil {
					return fmt.Errorf("linker: %s: '%s': %w", obj.path, obj.syms[rela.symIdx].name, err)
				}

			case rAArch64Abs64:
				// Write 64-bit absolute address into the pool entry (2 uint32 words).
				addr := va + uint64(rela.addend)
				cb.instrs[wordIdx] = uint32(addr)
				cb.instrs[wordIdx+1] = uint32(addr >> 32)

			case rAArch64Call26:
				if opts.musl && va == 0 {
					// A call to an undefined weak function branches to the next
					// instruction (AArch64 ELF ABI).
					cb.instrs[wordIdx] = encNOP()
					continue
				}
				// Patch BL instruction: offset = (sym_va - instr_va) / 4
				instrVA := lnkCodeBase + uint64(wordIdx)*4
				offset := int64(va) - int64(instrVA) + rela.addend
				if offset < -1<<27 || offset >= 1<<27 {
					return fmt.Errorf("linker: %s: call to '%s' is out of range (%d bytes)", obj.path, obj.syms[rela.symIdx].name, offset)
				}
				cb.instrs[wordIdx] = cb.instrs[wordIdx]&0xFC000000 | uint32(offset/4)&0x3FFFFFF

			default:
				if opts.musl {
					return fmt.Errorf("linker: %s: unsupported relocation type %d in .rela.text", obj.path, rela.rtype)
				}
			}
		}

		// patchData applies the relocations of a data section of size bytes
		// that starts at off in the merged data.
		patchData := func(section string, relas []lnkRela, off, size uint64) error {
			for _, rela := range relas {
				va, err := resolve(rela, "rela"+section)
				if err != nil {
					return err
				}
				if rela.rtype != rAArch64Abs64 {
					if opts.musl {
						return fmt.Errorf("linker: %s: unsupported relocation type %d in .rela%s", obj.path, rela.rtype, section)
					}
					continue
				}
				if rela.offset+8 > size {
					return fmt.Errorf("linker: %s: relocation at offset %d of %s, which has %d bytes", obj.path, rela.offset, section, size)
				}
				binary.LittleEndian.PutUint64(dataBytes[off+rela.offset:], va+uint64(rela.addend))
			}
			return nil
		}
		if err := patchData(".data", obj.dataRelas, obj.dataOff, uint64(len(obj.dataData))); err != nil {
			return err
		}
		for _, ch := range obj.chunks {
			if err := patchData(ch.section, ch.relas, ch.off, uint64(len(ch.data))); err != nil {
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

	// ── write ET_EXEC ELF ─────────────────────────────────────────────────
	codeFileSz := lnkHdrEnd + totalCodeBytes
	rodataFileOff := nextPage(lnkHdrEnd + totalCodeBytes)
	rodataFileSz := totalRodata

	dataFileOff := nextPage(rodataFileOff + totalRodata)
	dataFileSz := totalData

	entryVA := uint64(0)
	if idx, ok := cb.labels["_start"]; ok {
		entryVA = lnkCodeBase + uint64(idx)*4
	} else if opts.musl {
		entryVA = symVA[muslEntry] // an input object defines its own _start
	}

	out, err := os.OpenFile(outpath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		return fmt.Errorf("linker: %w", err)
	}
	defer out.Close()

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
		Shoff:     0,
		Ehsize:    64,
		Phentsize: 56,
		Phnum:     uint16(lnkPhdrs),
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
	// PT_LOAD — data (RW, initialized).
	write(elf.Prog64{
		Type:   uint32(elf.PT_LOAD),
		Flags:  uint32(elf.PF_R | elf.PF_W),
		Off:    dataFileOff,
		Vaddr:  dataBase,
		Paddr:  dataBase,
		Filesz: dataFileSz,
		Memsz:  dataFileSz,
		Align:  pageSize,
	})
	// PT_LOAD — bss (RW, zero-initialized).
	write(elf.Prog64{
		Type:   uint32(elf.PT_LOAD),
		Flags:  uint32(elf.PF_R | elf.PF_W),
		Off:    0,
		Vaddr:  bssBase,
		Paddr:  bssBase,
		Filesz: 0,
		Memsz:  totalBss,
		Align:  pageSize,
	})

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

	if err != nil {
		return fmt.Errorf("linker: write: %w", err)
	}
	return nil
}
