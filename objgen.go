// objgen.go — ELF relocatable object files (ET_REL). The code in them is the
// target's (codeArch.genCode).
//
// Generates a .o file suitable for linking with the gaston linker.
//
// Fixed section layout (indices 0–9):
//
//	[0] NULL
//	[1] .text      — machine code (default functions)
//	[2] .rodata    — string literals and const objects (rodata.go)
//	[3] .data      — initialized global scalars (default)
//	[4] .bss       — uninitialized globals (SHT_NOBITS, default)
//	[5] .symtab    — symbol table
//	[6] .strtab    — symbol name strings
//	[7] .rela.text — relocations for .text
//	[8] .rela.data — relocations for .data
//	[9] .shstrtab  — section name strings
//
// Dynamic custom sections (indices 10+):
//
//	Each unique custom exec section gets two indices: the section itself,
//	then its .rela.<name> companion.
//	Each unique custom data/rodata section gets one index, and a second one
//	for its .rela.<name> companion if its data holds addresses. After them
//	comes .rela.rodata, if a const object holds an address. With -g the
//	debug sections are the last ones.
//
// Symbol naming:
//
//	Functions   → "<name>" (STB_GLOBAL, STT_FUNC, in their section)
//	Global vars → "<name>" (STB_GLOBAL, STT_OBJECT, in their section)
//	Str lits    → ".str<n>" (STB_LOCAL,  STT_OBJECT, in .rodata)
//
// Relocations:
//
//	Code:                        those of the code generator (codeResult),
//	                             in the order of their offsets
//	Address in initialized data: the target's for 8 bytes (asmArch.dataReloc)
package main

import (
	"bytes"
	"cmp"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strings"
)

// objShstrtab is the fixed section-name string table content and offsets.
var objShstrtab = []byte("\x00.shstrtab\x00.text\x00.rodata\x00.data\x00.bss\x00.symtab\x00.strtab\x00.rela.text\x00.rela.data\x00")

const (
	shstrShstrtab = 1
	shstrText     = 11
	shstrRodata   = 17
	shstrData     = 25
	shstrBss      = 31
	shstrSymtab   = 36
	shstrStrtab   = 44
	shstrRelaText = 52
	shstrRelaData = 63
)

// Section indices in the generated .o file.
const (
	objSecNull     = 0
	objSecText     = 1
	objSecRodata   = 2
	objSecData     = 3
	objSecBss      = 4
	objSecSymtab   = 5
	objSecStrtab   = 6
	objSecRelaText = 7
	objSecRelaData = 8
	objSecShstrtab = 9
	objNumSections = 10
)

// funcLabel returns the global entry label for a C function.
// No prefix — symbols match standard C conventions so that user code
// and library code (libc, picolibc) link together naturally.
func funcLabel(name string) string { return name }

func codeLabel(fn, extra string) string { return fmt.Sprintf("gaston_%s_%s", fn, extra) }

// strtabBuilder accumulates a .strtab / .shstrtab byte slice.
type strtabBuilder struct {
	data []byte
}

// fcommon (-fcommon) makes an uninitialized global a common symbol, which the
// linker merges with the others of its name.
var fcommon bool

func newStrtab() *strtabBuilder {
	return &strtabBuilder{data: []byte{0}} // index 0 = empty string
}

// add appends name + NUL and returns the byte index of name.
func (s *strtabBuilder) add(name string) uint32 {
	idx := uint32(len(s.data))
	s.data = append(s.data, []byte(name)...)
	s.data = append(s.data, 0)
	return idx
}

// get returns the name at byte index idx.
func (s *strtabBuilder) get(idx uint32) string {
	name, _, _ := bytes.Cut(s.data[idx:], []byte{0})
	return string(name)
}

// genObjectBytes compiles irp to an in-memory ET_REL ELF byte slice.
func genObjectBytes(irp *IRProgram) ([]byte, error) {
	var buf bytes.Buffer
	notes, err := genObjectTo(irp, &buf)
	if err != nil {
		return nil, err
	}
	if targetSystem.format == formatMachO {
		return machoFromELF(buf.Bytes(), irp.SymAttrs, notes) // macho.go
	}
	return buf.Bytes(), nil
}

// genObjectFile compiles irp to an ET_REL object file at outpath.
func genObjectFile(irp *IRProgram, outpath string) error {
	data, err := genObjectBytes(irp)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(outpath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return fmt.Errorf("genObjectFile: %w", err)
	}
	defer f.Close()
	_, err = f.Write(data)
	return err
}

// isDataSection reports whether name is one of the sections that gaston puts
// objects in when the program names none, or one of the arrays of pointers
// that are run at start-up and exit. A function cannot be in them.
func isDataSection(name string) bool {
	switch name {
	case ".data", ".bss", stdRodata, ".tdata", ".tbss":
		return true
	}
	return dataSectionType(name) != elf.SHT_PROGBITS
}

// dataSectionType is the ELF type of a data section: the arrays of
// constructors and destructors have types of their own, with or without a
// priority suffix.
func dataSectionType(name string) elf.SectionType {
	if name == ".tbss" {
		return elf.SHT_NOBITS
	}
	for _, a := range pointerArraySections {
		if name == a.name || strings.HasPrefix(name, a.name+".") {
			return a.typ
		}
	}
	return elf.SHT_PROGBITS
}

// pointerArraySections are the sections whose contents the C library runs at
// start-up and exit.
var pointerArraySections = []struct {
	name string
	typ  elf.SectionType
}{
	{".preinit_array", elf.SHT_PREINIT_ARRAY},
	{".init_array", elf.SHT_INIT_ARRAY},
	{".fini_array", elf.SHT_FINI_ARRAY},
}

// genObjectTo compiles irp to a Linux ARM64 ET_REL ELF, writing to w. What
// the assembly of the file says of an object file for macOS is returned, nil
// if it has none or the target is another.
func genObjectTo(irp *IRProgram, w io.Writer) (*machoNotes, error) {
	// What an unwinder of macOS needs of each function, by the name of
	// its symbol (machounwind.go).
	var frames map[string]frameSteps
	if targetSystem.format == formatMachO {
		frames = map[string]frameSteps{}
	}
	if len(irp.FileAsm)+len(irp.Asms) == 0 {
		if err := genCObject(irp, nil, frames, w); err != nil || frames == nil {
			return nil, err
		}
		return &machoNotes{frames: frames}, nil
	}
	// Assembler text goes in between (asmunit.go).
	unit := newAsmUnit(irp.FileAsm)
	var c bytes.Buffer
	if err := genCObject(irp, unit, frames, &c); err != nil {
		return nil, err
	}
	object, err := unit.merge(c.Bytes())
	if err != nil {
		return nil, err
	}
	_, err = w.Write(object)
	notes := unit.notes()
	if notes != nil {
		notes.frames = frames
	}
	return notes, err
}

// genCObject writes the object of the C code. The text of asm statements that
// are not instructions only goes to unit, and room for it is left. frames
// gets the frame of each function, if it is not nil.
func genCObject(irp *IRProgram, unit *asmUnit, frames map[string]frameSteps, w io.Writer) error {
	refs := newSymbolRefs(irp) // pic.go
	// ── partition globals ──────────────────────────────────────────────────
	// Only locally-defined (non-extern) globals get storage.
	// Globals with a custom SectionName go into their own section, not .data/.bss.
	type globalSlot struct {
		gbl       IRGlobal
		inData    bool   // initialized scalar → .data; else → .bss
		inRodata  bool   // const → .rodata, at dataOff there (rodata.go)
		isCommon  bool   // true for non-static uninitialized globals (SHN_COMMON; linker merges)
		dataOff   uint64 // byte offset within .data
		bssOff    uint64 // byte offset within .bss
		customOff uint64 // byte offset within the custom section data
	}
	var slots []globalSlot       // default-section globals
	var customSlots []globalSlot // custom-section globals
	var dataTotal, bssTotal uint64
	// customSecData: section name → accumulated bytes for that custom section
	customSecData := make(map[string][]byte)
	customSecAlign := make(map[string]uint64)
	customSecReadOnly := make(map[string]bool) // every object in it is const

	// dataReloc is an address stored in initialized data.
	type dataReloc struct {
		section string // custom section holding it; "" for .data
		offset  uint64 // byte offset within that section
		symbol  string // symbol name to relocate against
		addend  int64  // constant addend (e.g. for &arr[i])
		code    string // if not "", a label in the function symbol
		minus   string // if not "", the label in it that a distance of size bytes is from
		size    int
	}
	var dataRelocs []dataReloc
	addDataRelocs := func(section string, off uint64, rels []InitReloc) {
		for _, rel := range rels {
			dataRelocs = append(dataRelocs, dataReloc{section, off + uint64(rel.ByteOff), rel.Label, rel.Addend, rel.Code, rel.Minus, rel.Size})
		}
	}

	// ── .rodata layout ────────────────────────────────────────────────────
	// The string literals, then the const objects.
	type rodataEntry struct {
		label  string
		bytes  []byte
		offset uint64
	}
	var rodataList []rodataEntry
	var rodataTotal uint64
	strLits, cstrings := irp.StrLits, 0
	if targetSystem.format == formatMachO {
		strLits, cstrings = cStringsFirst(irp.StrLits)
	}
	cstringEnd := uint64(0) // for Mach-O: where the literals of __cstring end
	for i, sl := range strLits {
		if i == cstrings && i > 0 {
			// What follows is another section there, which begins as
			// aligned as this one.
			rodataTotal = uint64(alignUp(int(rodataTotal), irp.rodataAlign()))
			cstringEnd = rodataTotal
		}
		b := append([]byte(sl.Content), 0)
		align, _ := scalarSize(sl.Elem)
		rodataTotal = uint64(alignUp(int(rodataTotal), align))
		rodataList = append(rodataList, rodataEntry{sl.Label, b, rodataTotal})
		rodataTotal += uint64(len(b))
	}
	if cstrings > 0 && cstrings == len(strLits) {
		rodataTotal = uint64(alignUp(int(rodataTotal), irp.rodataAlign()))
		cstringEnd = rodataTotal
	}
	rodataAlign := 8

	secAlign := 8 // of the data sections: enough for every object in them
	place := func(total *uint64, gbl IRGlobal) uint64 {
		secAlign = max(secAlign, gbl.Align)
		off := uint64(alignUp(int(*total), gbl.Align))
		*total = off + uint64(gbl.Size)
		return off
	}
	aliased := make(map[string]bool) // targets of aliases
	for _, a := range irp.Aliases {
		aliased[a.Target] = true
	}
	for _, gbl := range irp.Globals {
		if gbl.IsExtern {
			continue
		}
		if gbl.IsThread {
			var err error
			if gbl.SectionName, err = threadSection(gbl); err != nil {
				return err
			}
		}
		sl := globalSlot{gbl: gbl}
		common := fcommon && gbl.SectionName == "" && len(gbl.InitData) == 0 && !gbl.IsStatic && !gbl.IsWeak && !aliased[gbl.Name]
		switch {
		case gbl.SectionName == stdRodata, gbl.SectionName == "" && gbl.ReadOnly && !common:
			// Initialized or not: no object here is in .bss.
			sl.inRodata = true
			rodataAlign = max(rodataAlign, gbl.Align)
			sl.dataOff = uint64(alignUp(int(rodataTotal), gbl.Align))
			rodataTotal = sl.dataOff + uint64(gbl.Size)
			addDataRelocs(stdRodata, sl.dataOff, gbl.InitRelocs)
		case gbl.SectionName != "":
			// Custom-section global — all go into their named section as data.
			secName := gbl.SectionName
			customSecAlign[secName] = max(customSecAlign[secName], uint64(gbl.Align))
			if _, seen := customSecData[secName]; !seen || !gbl.ReadOnly {
				customSecReadOnly[secName] = gbl.ReadOnly
			}
			data := customSecData[secName]
			sl.customOff = uint64(alignUp(len(data), gbl.Align))
			data = append(data, make([]byte, int(sl.customOff)+gbl.Size-len(data))...)
			copy(data[sl.customOff:], gbl.InitData)
			customSecData[secName] = data
			addDataRelocs(secName, sl.customOff, gbl.InitRelocs)
			sl.inData = true // custom section is always treated as data-like
			customSlots = append(customSlots, sl)
			continue
		case len(gbl.InitData) > 0:
			sl.inData = true
			sl.dataOff = place(&dataTotal, gbl)
		case common:
			// Non-static uninitialized global → SHN_COMMON (tentative definition).
			// The linker merges all COMMON symbols with the same name across TUs,
			// which is the correct C semantic for file-scope declarations without
			// initializers (e.g. `int x;` in a header included by multiple .c files).
			sl.isCommon = true
		default:
			// Otherwise .bss. That is every uninitialized global unless -fcommon
			// was given, as with GCC since 10. A static, weak or aliased one is
			// here even then: the linker allocates a common symbol, so an alias
			// cannot share its address.
			sl.bssOff = place(&bssTotal, gbl)
		}
		slots = append(slots, sl)
	}

	// ── .data section bytes ────────────────────────────────────────────────
	dataBytes := make([]byte, dataTotal)
	for _, sl := range slots {
		if sl.inData {
			if len(sl.gbl.InitData) > 0 {
				copy(dataBytes[sl.dataOff:], sl.gbl.InitData)
				addDataRelocs("", sl.dataOff, sl.gbl.InitRelocs)
			}
		}
	}

	rodataBytes := make([]byte, rodataTotal)
	for _, re := range rodataList {
		copy(rodataBytes[re.offset:], re.bytes)
	}
	for _, sl := range slots {
		if sl.inRodata {
			copy(rodataBytes[sl.dataOff:], sl.gbl.InitData)
		}
	}

	// ── set of locally-defined function names (per section) ──────────────────
	// localFuncsBySection[secName] = set of function names defined in that section.
	// "" means the default .text section.
	// Cross-section calls must have a relocation so the linker resolves them.
	// So must the call of a weak function: the definition here is the one
	// called only if no other file has a strong one, which the linker knows.
	localFuncsBySection := make(map[string]map[string]bool)
	localFuncsBySection[""] = make(map[string]bool)
	for _, fn := range irp.Funcs {
		sec := fn.SectionName
		if _, ok := localFuncsBySection[sec]; !ok {
			localFuncsBySection[sec] = make(map[string]bool)
		}
		if !fn.IsStatic && (fn.IsWeak || irp.SymAttrs[fn.Name] != nil && irp.SymAttrs[fn.Name].Weak || !refs.bindsHere(fn.Name, true)) {
			continue
		}
		localFuncsBySection[sec][fn.Name] = true
	}

	// ── code generation ────────────────────────────────────────────────────
	// genSection generates the functions of one section, "" for .text.
	tables := newCodeTables(irp)
	genSection := func(section string, funcs []*IRFunc) (*codeResult, error) {
		code, err := tgt.code.genCode(&codeInput{tables: tables, irp: irp, funcs: funcs, local: localFuncsBySection[section], refs: refs, unit: unit,
			record: frames != nil || irp.Debug != nil})
		if err == nil && unit != nil {
			unit.placeTargets(cmp.Or(section, ".text"), code)
		}
		return code, err
	}

	// Collect unique custom section names (preserving order of first appearance).
	customSecOrder := []string{}
	customSecSeen := make(map[string]bool)

	// Partition functions: default vs custom-section.
	var defaultFuncs []*IRFunc
	// customFuncsBySection maps section name → list of IRFunc
	customFuncsBySection := make(map[string][]*IRFunc)
	for _, fn := range irp.Funcs {
		if fn.SectionName != "" {
			if !customSecSeen[fn.SectionName] {
				customSecSeen[fn.SectionName] = true
				customSecOrder = append(customSecOrder, fn.SectionName)
			}
			customFuncsBySection[fn.SectionName] = append(customFuncsBySection[fn.SectionName], fn)
		} else {
			defaultFuncs = append(defaultFuncs, fn)
		}
	}
	// Also collect custom section names from custom-section globals.
	for _, sl := range customSlots {
		name := sl.gbl.SectionName
		if !customSecSeen[name] {
			customSecSeen[name] = true
			customSecOrder = append(customSecOrder, name)
		}
	}

	// Sort custom section names for deterministic output within exec/data groups.
	// Actually preserve insertion order (first appearance) for predictability.
	// customSecOrder already has insertion-order.

	text, err := genSection("", defaultFuncs)
	if err != nil {
		return err
	}

	// Generate custom-section functions, section by section.
	type customExecSection struct {
		name    string
		secIdx  uint16 // assigned ELF section index
		relaIdx uint16 // assigned ELF rela section index
		code    *codeResult
	}
	var customExecList []*customExecSection

	nextSecIdx := uint16(objNumSections)

	// Separate exec sections from data sections among custom sections.
	// Exec = a function is in it, whatever its name; everything else is data.
	customExecByName := make(map[string]*customExecSection)

	// Determine which custom sections are exec vs data.
	// We process exec sections first (for section index assignment).
	// Collect exec custom section names (those that have functions).
	execCustomNames := []string{}
	for _, name := range customSecOrder {
		fns := customFuncsBySection[name]
		if len(fns) == 0 {
			continue
		}
		if isDataSection(name) {
			return fmt.Errorf("genObjectFile: section %q holds objects; function '%s' cannot be placed in it", name, fns[0].Name)
		}
		execCustomNames = append(execCustomNames, name)
	}
	// Also include exec names that appear in customFuncsBySection but may not be in customSecOrder.
	// (They should be, since we added them above.)

	for _, secName := range execCustomNames {
		ces := &customExecSection{
			name:    secName,
			secIdx:  nextSecIdx,
			relaIdx: nextSecIdx + 1,
		}
		nextSecIdx += 2
		customExecByName[secName] = ces
		customExecList = append(customExecList, ces)

		if ces.code, err = genSection(secName, customFuncsBySection[secName]); err != nil {
			return err
		}
	}

	codes := []*codeResult{text}
	for _, ces := range customExecList {
		codes = append(codes, ces.code)
	}
	if frames != nil {
		for _, code := range codes {
			for _, fn := range code.funcs {
				frames[funcLabel(fn.fn.Name)] = fn.steps
			}
		}
	}

	// The variables whose address is taken, by code or by data.
	used := map[string]bool{}
	for _, code := range codes {
		for name := range code.used {
			used[name] = true
		}
	}
	for _, dr := range dataRelocs {
		used[dr.symbol] = true
	}

	// What a debugger reads (dwarf5.go).
	type debugSec struct {
		*debugOut
		name, relaName   uint32
		idx              int
		dataOff, relaOff uint64
		rela             []byte
	}
	var debugList []*debugSec
	if irp.Debug != nil {
		for _, out := range debugSections(irp, codes, used) {
			debugList = append(debugList, &debugSec{debugOut: out})
		}
	}

	// Assign section indices for custom data sections.
	type customDataSection struct {
		name    string
		secIdx  uint16
		relaIdx uint16 // 0: the section holds no addresses
		data    []byte
		rela    []byte
	}
	hasRelocs := make(map[string]bool)
	for _, dr := range dataRelocs {
		if dr.minus == "" {
			hasRelocs[dr.section] = true
		}
	}
	var customDataList []*customDataSection
	customDataByName := make(map[string]*customDataSection)

	for _, sl := range customSlots {
		name := sl.gbl.SectionName
		if _, isExec := customExecByName[name]; isExec {
			return fmt.Errorf("genObjectFile: section %q holds functions; variable '%s' cannot be placed in it", name, sl.gbl.Name)
		}
		if _, already := customDataByName[name]; already {
			continue
		}
		cds := &customDataSection{name: name, secIdx: nextSecIdx, data: customSecData[name]}
		nextSecIdx++
		if hasRelocs[name] {
			cds.relaIdx = nextSecIdx
			nextSecIdx++
		}
		customDataByName[name] = cds
		customDataList = append(customDataList, cds)
	}

	// .rela.rodata, if a const object holds an address.
	var rodataRelaIdx uint16
	if hasRelocs[stdRodata] {
		rodataRelaIdx = nextSecIdx
		nextSecIdx++
	}

	// ── build dynamic shstrtab ─────────────────────────────────────────────
	// Start with the fixed bytes, then append custom section names.
	shstrtab := &strtabBuilder{data: bytes.Clone(objShstrtab)}

	// The last section is .note.GNU-stack: without it GNU ld may give a
	// program that has this object a stack it can execute.
	totalSections := int(nextSecIdx) + 1
	// But for the debug sections, each with its relocations.
	for _, d := range debugList {
		d.idx = totalSections
		d.name = shstrtab.add(d.sec.elfName())
		if totalSections++; len(d.relas) > 0 {
			d.relaName = shstrtab.add(".rela" + d.sec.elfName())
			totalSections++
		}
	}

	// customShstrOff[name] = offset of the section name in shstrtab.
	customShstrOff := make(map[string]uint32)

	for _, ces := range customExecList {
		for _, name := range []string{ces.name, ".rela" + ces.name} {
			customShstrOff[name] = shstrtab.add(name)
		}
	}
	// For data sections: the name, and the .rela name if there is one.
	for _, cds := range customDataList {
		names := []string{cds.name}
		if cds.relaIdx != 0 {
			names = append(names, ".rela"+cds.name)
		}
		for _, name := range names {
			customShstrOff[name] = shstrtab.add(name)
		}
	}

	// ── build .symtab and .strtab ─────────────────────────────────────────
	strtab := newStrtab()

	type symRec struct {
		nameIdx uint32
		info    uint8
		other   uint8
		shndx   uint16
		value   uint64
		size    uint64
	}

	var syms []symRec

	// [0]: null symbol
	syms = append(syms, symRec{})

	// Section symbols (STB_LOCAL, STT_SECTION).
	sectionSyms := map[uint16]int{} // by section
	sectionSym := func(shndx uint16) symRec {
		sectionSyms[shndx] = len(syms)
		return symRec{info: (0 << 4) | 3, shndx: shndx} // STB_LOCAL|STT_SECTION
	}
	syms = append(syms, sectionSym(objSecText))   // [1]
	syms = append(syms, sectionSym(objSecRodata)) // [2]
	syms = append(syms, sectionSym(objSecData))   // [3]
	syms = append(syms, sectionSym(objSecBss))    // [4]

	// Section symbols for custom sections.
	firstExecSym := len(syms) // that of customExecList[0]
	for _, ces := range customExecList {
		syms = append(syms, sectionSym(ces.secIdx))
	}
	for _, cds := range customDataList {
		syms = append(syms, sectionSym(cds.secIdx))
	}

	var debugSyms [dwarfSecs]int
	for _, d := range debugList {
		debugSyms[d.sec] = len(syms)
		syms = append(syms, sectionSym(uint16(d.idx)))
	}

	// String literal local symbols (STB_LOCAL, STT_OBJECT, in .rodata).
	strSymIdx := make(map[string]int) // label → symtab index
	for _, re := range rodataList {
		idx := len(syms)
		strSymIdx[re.label] = idx
		nameIdx := strtab.add(strLitSymbol(re.label))
		syms = append(syms, symRec{
			nameIdx: nameIdx,
			info:    (0 << 4) | 1, // STB_LOCAL | STT_OBJECT
			shndx:   objSecRodata,
			value:   re.offset,
			size:    uint64(len(re.bytes)),
		})
	}

	if cstringEnd > 0 {
		syms = append(syms, symRec{nameIdx: strtab.add(machoCStringEndSymbol), shndx: objSecRodata, value: cstringEnd})
	}

	// ELF requires STB_LOCAL symbols to appear before STB_GLOBAL/STB_WEAK symbols.
	// Pass 1: emit static (STB_LOCAL) function symbols.
	funcSymIdx := make(map[string]int) // C-minus name → symtab index
	for _, fn := range defaultFuncs {
		if !fn.IsStatic {
			continue
		}
		label := funcLabel(fn.Name)
		at, ok := text.labels[label]
		if !ok {
			return fmt.Errorf("genObjectFile: function label %q not found", label)
		}
		idx := len(syms)
		funcSymIdx[fn.Name] = idx
		nameIdx := strtab.add(label)
		syms = append(syms, symRec{
			nameIdx: nameIdx,
			info:    (0 << 4) | 2, // STB_LOCAL | STT_FUNC
			shndx:   objSecText,
			value:   at,
		})
	}

	// slotSection is where a variable of the standard sections lies.
	slotSection := func(sl globalSlot) (shndx uint16, value uint64) {
		switch {
		case sl.inRodata:
			return objSecRodata, sl.dataOff
		case sl.inData:
			return objSecData, sl.dataOff
		}
		return objSecBss, sl.bssOff
	}

	// Pass 1b: static variables as STB_LOCAL.
	globalSymIdx := make(map[string]int) // C-minus name → symtab index
	for _, sl := range slots {
		if !sl.gbl.IsStatic {
			continue
		}
		idx := len(syms)
		globalSymIdx[sl.gbl.Name] = idx
		nameIdx := strtab.add(sl.gbl.Name)
		shndx, value := slotSection(sl)
		syms = append(syms, symRec{
			nameIdx: nameIdx,
			info:    (0 << 4) | 1, // STB_LOCAL | STT_OBJECT
			shndx:   shndx,
			value:   value,
			size:    uint64(sl.gbl.Size),
		})
	}

	// Symbols of custom-section functions and variables: the static ones here,
	// among the locals, the others below.
	customFuncSyms := func(static bool) error {
		for _, ces := range customExecList {
			for _, fn := range customFuncsBySection[ces.name] {
				if fn.IsStatic != static {
					continue
				}
				label := funcLabel(fn.Name)
				at, ok := ces.code.labels[label]
				if !ok {
					return fmt.Errorf("genObjectFile: custom function label %q not found", label)
				}
				binding := uint8(elf.STB_GLOBAL)
				if static {
					binding = uint8(elf.STB_LOCAL)
				} else if fn.IsWeak {
					binding = uint8(elf.STB_WEAK)
				}
				funcSymIdx[fn.Name] = len(syms)
				syms = append(syms, symRec{
					nameIdx: strtab.add(label),
					info:    binding<<4 | uint8(elf.STT_FUNC),
					shndx:   ces.secIdx,
					value:   at,
				})
			}
		}
		return nil
	}
	customVarSyms := func(static bool) {
		for _, sl := range customSlots {
			if sl.gbl.IsStatic != static {
				continue
			}
			binding := uint8(elf.STB_GLOBAL)
			if static {
				binding = uint8(elf.STB_LOCAL)
			} else if sl.gbl.IsWeak {
				binding = uint8(elf.STB_WEAK)
			}
			globalSymIdx[sl.gbl.Name] = len(syms)
			syms = append(syms, symRec{
				nameIdx: strtab.add(sl.gbl.Name),
				info:    binding<<4 | sl.gbl.symbolType(),
				shndx:   customDataByName[sl.gbl.SectionName].secIdx,
				value:   sl.customOff,
				size:    uint64(sl.gbl.Size),
			})
		}
	}
	if err := customFuncSyms(true); err != nil {
		return err
	}
	customVarSyms(true)

	aliasSymIdx := make(map[string]int) // alias name → symtab index
	for _, a := range irp.Aliases {
		if a.IsStatic {
			aliasSymIdx[a.Name] = len(syms)
			syms = append(syms, symRec{nameIdx: strtab.add(a.Name)}) // the rest when all symbols are known
		}
	}

	// First global symbol index (all STB_LOCAL symbols emitted above this point).
	firstGlobal := len(syms)

	// Pass 2: global/weak function symbols (STB_GLOBAL, STT_FUNC).
	for _, fn := range defaultFuncs {
		if fn.IsStatic {
			continue
		}
		label := funcLabel(fn.Name)
		at, ok := text.labels[label]
		if !ok {
			return fmt.Errorf("genObjectFile: function label %q not found", label)
		}
		idx := len(syms)
		funcSymIdx[fn.Name] = idx
		nameIdx := strtab.add(label)
		binding := uint8(1) // STB_GLOBAL
		if fn.IsWeak {
			binding = 2 // STB_WEAK
		}
		syms = append(syms, symRec{
			nameIdx: nameIdx,
			info:    (binding << 4) | 2, // STB_{GLOBAL,WEAK} | STT_FUNC
			shndx:   objSecText,
			value:   at,
		})
	}

	if err := customFuncSyms(false); err != nil {
		return err
	}

	// Global symbols for locally-defined default variables (non-static only; static emitted above).
	for _, sl := range slots {
		if sl.gbl.IsStatic {
			continue // already emitted as STB_LOCAL before firstGlobal
		}
		idx := len(syms)
		globalSymIdx[sl.gbl.Name] = idx
		nameIdx := strtab.add(sl.gbl.Name)
		sz := uint64(sl.gbl.Size)
		gblBinding := uint8(1) // STB_GLOBAL
		if sl.gbl.IsWeak {
			gblBinding = 2 // STB_WEAK
		}
		if sl.isCommon {
			// Tentative definition → SHN_COMMON.  ELF spec: value = alignment,
			// size = byte size.  The linker merges same-named COMMON symbols.
			alignment := uint64(sl.gbl.Align)
			syms = append(syms, symRec{
				nameIdx: nameIdx,
				info:    (gblBinding << 4) | 1, // STB_GLOBAL | STT_OBJECT
				shndx:   uint16(elf.SHN_COMMON),
				value:   alignment,
				size:    sz,
			})
		} else {
			shndx, value := slotSection(sl)
			syms = append(syms, symRec{
				nameIdx: nameIdx,
				info:    (gblBinding << 4) | 1, // STB_{GLOBAL,WEAK} | STT_OBJECT
				shndx:   shndx,
				value:   value,
				size:    sz,
			})
		}
	}

	customVarSyms(false)

	// Build alias name set for fast lookup — aliases must NOT appear as SHN_UNDEF.
	aliasTargets := make(map[string]string) // alias name → target name
	for _, a := range irp.Aliases {
		aliasTargets[a.Name] = a.Target
	}

	// Collect all extern symbol names referenced by address or by calls.
	externSymNames := make(map[string]int) // sym name → symtab index

	// Symbols of extern globals.
	for _, gbl := range irp.Globals {
		if gbl.IsExtern {
			if _, isAlias := aliasTargets[gbl.Name]; isAlias {
				continue // will be emitted as a defined alias symbol below
			}
			// Like gcc, emit no symbol for an object that is only declared,
			// be it weak or not: it must not make the link depend on a
			// definition.
			if !used[gbl.Name] {
				continue
			}
			if _, ok := externSymNames[gbl.Name]; !ok {
				idx := len(syms)
				externSymNames[gbl.Name] = idx
				nameIdx := strtab.add(gbl.Name)
				binding := uint8(1) // STB_GLOBAL
				if gbl.IsWeak {
					binding = 2 // STB_WEAK: may stay undefined, then resolves to 0
				}
				typ := uint8(elf.STT_NOTYPE)
				if gbl.IsThread {
					typ = uint8(elf.STT_TLS)
				}
				syms = append(syms, symRec{
					nameIdx: nameIdx,
					info:    binding<<4 | typ,
					shndx:   uint16(elf.SHN_UNDEF),
				})
			}
		}
	}

	// The functions that are called, in the order of the calls, section by section.
	// Skip symbols that are already defined locally (in any section of this TU),
	// since cross-section local calls still resolve within the same object.
	collectCalls := func(code *codeResult) {
		for _, ref := range code.refs {
			if ref.kind != refCall {
				continue
			}
			if _, isAlias := aliasTargets[ref.name]; isAlias {
				continue // will be emitted as a defined alias symbol below
			}
			// Skip if already defined as a local function (any section).
			if _, ok := funcSymIdx[ref.name]; ok {
				continue
			}
			if _, ok := externSymNames[ref.name]; !ok {
				externSymNames[ref.name] = len(syms)
				syms = append(syms, symRec{
					nameIdx: strtab.add(ref.name),
					info:    (1 << 4) | 0, // STB_GLOBAL | STT_NOTYPE
					shndx:   uint16(elf.SHN_UNDEF),
				})
			}
		}
	}
	collectCalls(text)
	for _, ces := range customExecList {
		collectCalls(ces.code)
	}

	// Ensure data reloc symbols are in the symbol table.
	for _, dr := range dataRelocs {
		if dr.code != "" {
			continue // relative to the section of the code
		}
		if _, ok := strSymIdx[dr.symbol]; ok {
			continue
		}
		if _, ok := globalSymIdx[dr.symbol]; ok {
			continue
		}
		if _, ok := funcSymIdx[dr.symbol]; ok {
			continue
		}
		if _, ok := externSymNames[dr.symbol]; ok {
			continue
		}
		// Add as extern.
		idx := len(syms)
		externSymNames[dr.symbol] = idx
		nameIdx := strtab.add(dr.symbol)
		syms = append(syms, symRec{
			nameIdx: nameIdx,
			info:    (1 << 4) | 0, // STB_GLOBAL | STT_NOTYPE
			shndx:   uint16(elf.SHN_UNDEF),
		})
	}

	// Build a map from alias name → alias target for chain resolution.
	aliasTargetMap := make(map[string]string, len(irp.Aliases))
	for _, a := range irp.Aliases {
		aliasTargetMap[a.Name] = a.Target
	}
	resolveAliasTarget := func(target string) string {
		seen := make(map[string]bool)
		for {
			next, ok := aliasTargetMap[target]
			if !ok || seen[target] {
				break
			}
			seen[target] = true
			target = next
		}
		return target
	}

	// Alias symbols have the value and the section of their target. A static
	// one has its entry already, among the local symbols.
	aliasSym := func(a IRAlias) (symRec, bool) {
		target := resolveAliasTarget(a.Target) // (e.g. gammal → gamma → lgamma)
		if i, ok := globalSymIdx[target]; ok {
			sym := syms[i]
			return symRec{info: sym.info & 0xf, shndx: sym.shndx, value: sym.value, size: sym.size}, true
		}
		label := funcLabel(target)
		if at, ok := text.labels[label]; ok {
			return symRec{info: uint8(elf.STT_FUNC), shndx: objSecText, value: at}, true
		}
		for _, ces := range customExecList {
			if at, ok := ces.code.labels[label]; ok {
				return symRec{info: uint8(elf.STT_FUNC), shndx: ces.secIdx, value: at}, true
			}
		}
		return symRec{}, false
	}
	for _, a := range irp.Aliases {
		sym, ok := aliasSym(a)
		if !ok {
			return fmt.Errorf("alias %q: target %q not found in object", a.Name, a.Target)
		}
		if a.IsStatic {
			sym.nameIdx = syms[aliasSymIdx[a.Name]].nameIdx
			syms[aliasSymIdx[a.Name]] = sym
			continue
		}
		sym.nameIdx = strtab.add(a.Name)
		sym.info |= uint8(elf.STB_GLOBAL) << 4
		aliasSymIdx[a.Name] = len(syms)
		syms = append(syms, sym)
	}

	// The size of a function symbol, and of an alias of one, is that of the
	// code at its address.
	type codeAt struct {
		shndx uint16
		value uint64
	}
	funcSizes := map[codeAt]uint64{}
	addSizes := func(code *codeResult, shndx uint16) {
		for label, end := range code.ends {
			start := code.labels[label]
			funcSizes[codeAt{shndx, start}] = end - start
		}
	}
	addSizes(text, objSecText)
	for _, ces := range customExecList {
		addSizes(ces.code, ces.secIdx)
	}
	for i, s := range syms {
		if elf.SymType(s.info&0xf) == elf.STT_FUNC {
			syms[i].size = funcSizes[codeAt{s.shndx, s.value}]
		}
	}

	// ── helper: build the rela records of a section ───────────────────────
	type relaRec struct {
		off    uint64
		info   uint64
		addend int64
	}

	mkRela := func(off uint64, symIdx int, typ uint32, addend int64) relaRec {
		return relaRec{
			off:    off,
			info:   uint64(symIdx)<<32 | uint64(typ),
			addend: addend,
		}
	}

	buildCodeRelas := func(code *codeResult) ([]relaRec, error) {
		var relas []relaRec
		for _, ref := range code.refs {
			// A string literal is a local symbol; functions and variables share
			// the other names. The target of a call may be a function of another
			// section or an alias, which externSymNames does not have.
			tables := []map[string]int{globalSymIdx, funcSymIdx, aliasSymIdx, externSymNames}
			switch ref.kind {
			case refString:
				tables = []map[string]int{strSymIdx}
			case refCall:
				tables = []map[string]int{funcSymIdx, aliasSymIdx, externSymNames}
			}
			symIdx, ok := 0, false
			for _, m := range tables {
				if symIdx, ok = m[ref.name]; ok {
					break
				}
			}
			if !ok && ref.kind == refFunc {
				// A function that this file only declares.
				symIdx, ok = len(syms), true
				externSymNames[ref.name] = symIdx
				syms = append(syms, symRec{
					nameIdx: strtab.add(ref.name),
					info:    (1 << 4) | 2, // STB_GLOBAL | STT_FUNC
					shndx:   uint16(elf.SHN_UNDEF),
				})
			}
			if !ok {
				return nil, fmt.Errorf("genObjectFile: no symbol for %q, whose address the code takes", ref.name)
			}
			relas = append(relas, mkRela(ref.off, symIdx, ref.rtype, ref.addend))
		}
		return relas, nil
	}

	// ── build .rela.text ──────────────────────────────────────────────────
	relas, err := buildCodeRelas(text)
	if err != nil {
		return err
	}

	// Serialise .rela.text.
	relaBytes := make([]byte, len(relas)*24)
	for i, r := range relas {
		off := i * 24
		binary.LittleEndian.PutUint64(relaBytes[off:], r.off)
		binary.LittleEndian.PutUint64(relaBytes[off+8:], r.info)
		binary.LittleEndian.PutUint64(relaBytes[off+16:], uint64(r.addend))
	}

	// ── serialise .rela.data ──────────────────────────────────────────────
	relaRecs := make(map[string][]relaRec) // by dataReloc.section
	address, ok := tgt.asm.dataReloc(8, false)
	if !ok && len(dataRelocs) > 0 {
		return fmt.Errorf("genObjectFile: there is no relocation for an address in data")
	}
	for _, dr := range dataRelocs {
		if dr.code != "" {
			// Not relative to the function, whose symbol another file may override.
			label := codeLabel(dr.symbol, dr.code)
			secSym := int(objSecText)
			at, ok := text.labels[label]
			for i := 0; !ok && i < len(customExecList); i++ {
				secSym = firstExecSym + i
				at, ok = customExecList[i].code.labels[label]
			}
			if !ok {
				return fmt.Errorf("genObjectFile: no code for label %q", label)
			}
			if dr.minus != "" {
				// Two labels of one function: their distance is known here.
				from := codeLabel(dr.symbol, dr.minus)
				labels := text.labels
				if secSym != int(objSecText) {
					labels = customExecList[secSym-firstExecSym].code.labels
				}
				other, ok := labels[from]
				if !ok {
					return fmt.Errorf("genObjectFile: no code for label %q", from)
				}
				data := dataBytes
				switch dr.section {
				case "":
				case stdRodata:
					data = rodataBytes
				default:
					data = customDataByName[dr.section].data
				}
				distance := int64(at) - int64(other) + dr.addend
				for i := 0; i < dr.size; i++ {
					data[dr.offset+uint64(i)] = byte(distance >> (8 * uint(i)))
				}
				continue
			}
			relaRecs[dr.section] = append(relaRecs[dr.section], mkRela(dr.offset, secSym, address, int64(at)+dr.addend))
			continue
		}
		symIdx, ok := strSymIdx[dr.symbol]
		if !ok {
			symIdx, ok = globalSymIdx[dr.symbol]
		}
		if !ok {
			symIdx, ok = funcSymIdx[dr.symbol]
		}
		if !ok {
			symIdx, ok = externSymNames[dr.symbol]
		}
		if !ok {
			return fmt.Errorf("genObjectFile: no symbol for data reloc %q", dr.symbol)
		}
		relaRecs[dr.section] = append(relaRecs[dr.section], mkRela(dr.offset, symIdx, address, dr.addend))
	}
	serialiseRelas := func(recs []relaRec) []byte {
		bs := make([]byte, len(recs)*24)
		for i, r := range recs {
			off := i * 24
			binary.LittleEndian.PutUint64(bs[off:], r.off)
			binary.LittleEndian.PutUint64(bs[off+8:], r.info)
			binary.LittleEndian.PutUint64(bs[off+16:], uint64(r.addend))
		}
		return bs
	}
	relaDataBytes := serialiseRelas(relaRecs[""])
	relaRodataBytes := serialiseRelas(relaRecs[stdRodata])
	for _, cds := range customDataList {
		cds.rela = serialiseRelas(relaRecs[cds.name])
	}

	// ── build rela for each custom exec section ────────────────────────────
	type customRelaBytes struct {
		ces   *customExecSection
		bytes []byte
	}
	var customRelaList []customRelaBytes
	for _, ces := range customExecList {
		secRelas, err := buildCodeRelas(ces.code)
		if err != nil {
			return err
		}
		bs := make([]byte, len(secRelas)*24)
		for i, r := range secRelas {
			off := i * 24
			binary.LittleEndian.PutUint64(bs[off:], r.off)
			binary.LittleEndian.PutUint64(bs[off+8:], r.info)
			binary.LittleEndian.PutUint64(bs[off+16:], uint64(r.addend))
		}
		customRelaList = append(customRelaList, customRelaBytes{ces, bs})
	}

	distance, _ := tgt.asm.dataReloc(4, false) // in another debug section
	for _, d := range debugList {
		var recs []relaRec
		for _, r := range d.relas {
			switch {
			case r.to.symbol != "":
				i, ok := globalSymIdx[r.to.symbol]
				if !ok {
					i, ok = aliasSymIdx[r.to.symbol]
				}
				if !ok {
					return fmt.Errorf("genObjectFile: no symbol for %q, of which the debug information has the address", r.to.symbol)
				}
				addend := int64(0)
				if s := syms[i]; targetSystem.format == formatMachO && s.shndx != uint16(elf.SHN_COMMON) && !tables.threadLocal[r.to.symbol] {
					// As clang has it: by the place, not by the name.
					i, addend = sectionSyms[s.shndx], int64(s.value)
				}
				recs = append(recs, mkRela(r.off, i, address, addend))
			case r.to.sec != dwarfNone:
				recs = append(recs, mkRela(r.off, debugSyms[r.to.sec], distance, int64(r.to.off)))
			case r.to.code == 0:
				recs = append(recs, mkRela(r.off, objSecText, address, int64(r.to.off)))
			default:
				recs = append(recs, mkRela(r.off, firstExecSym+r.to.code-1, address, int64(r.to.off)))
			}
		}
		d.rela = serialiseRelas(recs)
	}

	// weak and visibility belong to the symbol, however it came into the table:
	// defined, common, alias or undefined.
	for i := range syms {
		s := &syms[i]
		if attrs := irp.SymAttrs[strtab.get(s.nameIdx)]; attrs != nil && s.info>>4 != uint8(elf.STB_LOCAL) {
			s.other = attrs.Visibility
			if attrs.Weak || attrs.WeakImport && s.shndx == uint16(elf.SHN_UNDEF) {
				s.info = uint8(elf.STB_WEAK)<<4 | s.info&0xf
			}
		}
	}

	// ── serialise .symtab ─────────────────────────────────────────────────
	symtabBytes := make([]byte, len(syms)*24)
	for i, s := range syms {
		off := i * 24
		binary.LittleEndian.PutUint32(symtabBytes[off:], s.nameIdx)
		symtabBytes[off+4] = s.info
		symtabBytes[off+5] = s.other
		binary.LittleEndian.PutUint16(symtabBytes[off+6:], s.shndx)
		binary.LittleEndian.PutUint64(symtabBytes[off+8:], s.value)
		binary.LittleEndian.PutUint64(symtabBytes[off+16:], s.size)
	}

	// ── compute file layout ───────────────────────────────────────────────
	// File layout (in order):
	//   ELF header (64 bytes)
	//   .text data
	//   .rodata data
	//   .data data
	//   .symtab data
	//   .strtab data
	//   .rela.text data
	//   .rela.data data
	//   custom exec section data (in order)
	//   custom rela data (in order, paired with exec sections)
	//   custom data section data (in order, each followed by its rela data)
	//   .rela.rodata data
	//   .shstrtab data
	//   Section header table (totalSections × 64 bytes)

	relaRodataName := shstrtab.add(".rela" + stdRodata)
	noteName := shstrtab.add(".note.GNU-stack")

	const elfHdr = 64
	const shdrSize = 64
	shdrTableSize := totalSections * shdrSize

	off := uint64(elfHdr)
	textOff := off
	off += uint64(len(text.text))

	rodataOff := off
	off += rodataTotal

	dataOff := off
	off += dataTotal

	symtabOff := off
	off += uint64(len(symtabBytes))

	strtabOff := off
	off += uint64(len(strtab.data))

	relaOff := off
	off += uint64(len(relaBytes))

	relaDataOff := off
	off += uint64(len(relaDataBytes))

	// Custom exec sections and their relas.
	type customSecFileOff struct {
		textOff uint64
		relaOff uint64
	}
	customExecOffsets := make([]customSecFileOff, len(customExecList))
	for i, ces := range customExecList {
		customExecOffsets[i].textOff = off
		off += uint64(len(ces.code.text))
		customExecOffsets[i].relaOff = off
		off += uint64(len(customRelaList[i].bytes))
	}

	// Custom data sections.
	customDataOffsets := make([]uint64, len(customDataList))
	for i, cds := range customDataList {
		customDataOffsets[i] = off
		if dataSectionType(cds.name) == elf.SHT_NOBITS {
			continue
		}
		off += uint64(len(cds.data) + len(cds.rela))
	}

	relaRodataOff := off
	off += uint64(len(relaRodataBytes))

	shstrtabOff := off
	off += uint64(len(shstrtab.data))

	for _, d := range debugList {
		d.dataOff = off
		d.relaOff = alignUp64(off+uint64(len(d.data)), 8)
		off = d.relaOff + uint64(len(d.rela))
	}

	// Align section header table to 8 bytes.
	for off%8 != 0 {
		off++
	}
	shdrOff := off

	// ── write ELF ────────────────────────────────────────────────────────
	var werr error
	write := func(data interface{}) {
		if werr != nil {
			return
		}
		werr = binary.Write(w, binary.LittleEndian, data)
	}
	writeBytes := func(b []byte) {
		if werr != nil {
			return
		}
		_, werr = w.Write(b)
	}

	// ELF header.
	var ident [elf.EI_NIDENT]byte
	copy(ident[:], elf.ELFMAG)
	ident[elf.EI_CLASS] = byte(elf.ELFCLASS64)
	ident[elf.EI_DATA] = byte(elf.ELFDATA2LSB)
	ident[elf.EI_VERSION] = byte(elf.EV_CURRENT)
	ident[elf.EI_OSABI] = byte(elf.ELFOSABI_NONE)

	ehdr := elf.Header64{
		Ident:     ident,
		Type:      uint16(elf.ET_REL),
		Machine:   uint16(tgt.machine),
		Version:   uint32(elf.EV_CURRENT),
		Entry:     0,
		Phoff:     0,
		Shoff:     shdrOff,
		Flags:     0,
		Ehsize:    uint16(elfHdr),
		Phentsize: 0,
		Phnum:     0,
		Shentsize: uint16(shdrSize),
		Shnum:     uint16(totalSections),
		Shstrndx:  uint16(objSecShstrtab),
	}
	write(ehdr)

	// Section data (fixed sections).
	writeBytes(text.text)
	writeBytes(rodataBytes)
	writeBytes(dataBytes)
	writeBytes(symtabBytes)
	writeBytes(strtab.data)
	writeBytes(relaBytes)
	writeBytes(relaDataBytes)

	// Custom exec sections and their rela sections.
	for i, ces := range customExecList {
		writeBytes(ces.code.text)
		writeBytes(customRelaList[i].bytes)
	}

	// Custom data sections.
	for _, cds := range customDataList {
		if dataSectionType(cds.name) == elf.SHT_NOBITS {
			continue
		}
		writeBytes(cds.data)
		writeBytes(cds.rela)
	}

	writeBytes(relaRodataBytes)

	// shstrtab.
	writeBytes(shstrtab.data)

	curOff := shstrtabOff + uint64(len(shstrtab.data))
	for _, d := range debugList {
		writeBytes(d.data)
		writeBytes(make([]byte, d.relaOff-d.dataOff-uint64(len(d.data))))
		writeBytes(d.rela)
		curOff = d.relaOff + uint64(len(d.rela))
	}

	// Padding before section header table.
	for curOff < shdrOff {
		writeBytes([]byte{0})
		curOff++
	}

	// Section header table.
	mkShdr := func(name uint32, typ uint32, flags uint64, addr, off2, size uint64, link, info uint32, align, entsize uint64) elf.Section64 {
		return elf.Section64{
			Name:      name,
			Type:      typ,
			Flags:     flags,
			Addr:      addr,
			Off:       off2,
			Size:      size,
			Link:      link,
			Info:      info,
			Addralign: align,
			Entsize:   entsize,
		}
	}

	// Write fixed section headers.
	write(mkShdr(0, uint32(elf.SHT_NULL), 0, 0, 0, 0, 0, 0, 0, 0))
	write(mkShdr(shstrText, uint32(elf.SHT_PROGBITS),
		uint64(elf.SHF_ALLOC|elf.SHF_EXECINSTR),
		0, textOff, uint64(len(text.text)), 0, 0, text.align, 0))
	write(mkShdr(shstrRodata, uint32(elf.SHT_PROGBITS),
		uint64(elf.SHF_ALLOC),
		0, rodataOff, rodataTotal, 0, 0, uint64(rodataAlign), 0))
	write(mkShdr(shstrData, uint32(elf.SHT_PROGBITS),
		uint64(elf.SHF_ALLOC|elf.SHF_WRITE),
		0, dataOff, dataTotal, 0, 0, uint64(secAlign), 0))
	write(mkShdr(shstrBss, uint32(elf.SHT_NOBITS),
		uint64(elf.SHF_ALLOC|elf.SHF_WRITE),
		0, dataOff+dataTotal, bssTotal, 0, 0, uint64(secAlign), 0))
	write(mkShdr(shstrSymtab, uint32(elf.SHT_SYMTAB),
		0, 0, symtabOff, uint64(len(symtabBytes)),
		uint32(objSecStrtab), uint32(firstGlobal), 8, 24))
	write(mkShdr(shstrStrtab, uint32(elf.SHT_STRTAB),
		0, 0, strtabOff, uint64(len(strtab.data)), 0, 0, 1, 0))
	write(mkShdr(shstrRelaText, uint32(elf.SHT_RELA),
		0, 0, relaOff, uint64(len(relaBytes)),
		uint32(objSecSymtab), uint32(objSecText), 8, 24))
	write(mkShdr(shstrRelaData, uint32(elf.SHT_RELA),
		0, 0, relaDataOff, uint64(len(relaDataBytes)),
		uint32(objSecSymtab), uint32(objSecData), 8, 24))
	write(mkShdr(shstrShstrtab, uint32(elf.SHT_STRTAB),
		0, 0, shstrtabOff, uint64(len(shstrtab.data)), 0, 0, 1, 0))

	// Custom exec section headers and their rela headers.
	for i, ces := range customExecList {
		secNameOff := customShstrOff[ces.name]
		relaNameStr := ".rela" + ces.name
		relaNameOff := customShstrOff[relaNameStr]

		write(mkShdr(secNameOff, uint32(elf.SHT_PROGBITS),
			uint64(elf.SHF_ALLOC|elf.SHF_EXECINSTR),
			0, customExecOffsets[i].textOff, uint64(len(ces.code.text)), 0, 0, ces.code.align, 0))
		write(mkShdr(relaNameOff, uint32(elf.SHT_RELA),
			0, 0, customExecOffsets[i].relaOff, uint64(len(customRelaList[i].bytes)),
			uint32(objSecSymtab), uint32(ces.secIdx), 8, 24))
	}

	// Custom data section headers.
	for i, cds := range customDataList {
		secNameOff := customShstrOff[cds.name]
		flags := dataSectionFlags(cds.name, customSecReadOnly[cds.name])
		write(mkShdr(secNameOff, uint32(dataSectionType(cds.name)),
			flags, 0, customDataOffsets[i], uint64(len(cds.data)), 0, 0, customSecAlign[cds.name], 0))
		if cds.relaIdx != 0 {
			write(mkShdr(customShstrOff[".rela"+cds.name], uint32(elf.SHT_RELA),
				0, 0, customDataOffsets[i]+uint64(len(cds.data)), uint64(len(cds.rela)),
				uint32(objSecSymtab), uint32(cds.secIdx), 8, 24))
		}
	}

	if rodataRelaIdx != 0 {
		write(mkShdr(relaRodataName, uint32(elf.SHT_RELA),
			0, 0, relaRodataOff, uint64(len(relaRodataBytes)),
			uint32(objSecSymtab), uint32(objSecRodata), 8, 24))
	}

	write(mkShdr(noteName, uint32(elf.SHT_PROGBITS), noteStackFlags(irp), 0, shstrtabOff, 0, 0, 0, 1, 0))

	for _, d := range debugList {
		flags, entsize := uint64(0), uint64(0)
		if d.sec == dwarfStr || d.sec == dwarfLineStr {
			flags, entsize = uint64(elf.SHF_MERGE|elf.SHF_STRINGS), 1
		}
		write(mkShdr(d.name, uint32(elf.SHT_PROGBITS), flags, 0, d.dataOff, uint64(len(d.data)), 0, 0, 1, entsize))
		if len(d.rela) > 0 {
			write(mkShdr(d.relaName, uint32(elf.SHT_RELA), uint64(elf.SHF_INFO_LINK), 0, d.relaOff, uint64(len(d.rela)),
				uint32(objSecSymtab), uint32(d.idx), 8, 24))
		}
	}

	if werr != nil {
		return fmt.Errorf("genObjectTo: write: %w", werr)
	}
	_ = shdrTableSize
	return nil
}
