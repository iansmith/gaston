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
	seg, name string
	flags     uint32
	align     int    // in bytes, a power of two
	data      []byte // nil if the section is zeroes that the file does not hold
	size      uint64
	relocs    []machoReloc
	addr      uint64
}

// machoReloc is one entry of the relocations of a section.
type machoReloc struct {
	addr   uint32 // from the start of the section
	sym    *machoSym
	addend int32 // of ARM64_RELOC_ADDEND, which names no symbol
	pcrel  bool
	length uint8 // the size is 1 << length bytes
	typ    uint8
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

// machoSectionOf says which section of Mach-O the ELF section s is. ok is
// false for a section that says something to a linker of ELF only.
func machoSectionOf(s *elf.Section) (sec *machoSection, ok bool, err error) {
	align := int(max(s.Addralign, 1))
	switch {
	case s.Type == elf.SHT_NULL, s.Type == elf.SHT_SYMTAB, s.Type == elf.SHT_STRTAB, s.Type == elf.SHT_RELA,
		s.Name == ".note.GNU-stack":
		return nil, false, nil
	case s.Flags&elf.SHF_TLS != 0 && s.Type == elf.SHT_NOBITS:
		return &machoSection{seg: "__DATA", name: "__thread_bss", flags: machoSecTLVZerofill, align: align}, true, nil
	case s.Flags&elf.SHF_TLS != 0:
		return &machoSection{seg: "__DATA", name: "__thread_data", flags: machoSecTLVRegular, align: align}, true, nil
	case s.Name == ".text":
		return &machoSection{seg: "__TEXT", name: "__text", flags: machoSecCode, align: align}, true, nil
	case s.Name == stdRodata:
		return &machoSection{seg: "__TEXT", name: "__const", align: align}, true, nil
	case s.Name == ".data":
		return &machoSection{seg: "__DATA", name: "__data", align: align}, true, nil
	case s.Name == relroSection:
		return &machoSection{seg: "__DATA", name: "__const", align: align}, true, nil
	case s.Name == ".bss":
		return &machoSection{seg: "__DATA", name: "__bss", flags: machoSecZerofill, align: align}, true, nil
	case s.Type == elf.SHT_INIT_ARRAY:
		// The constructors (initfini.go), and the functions that register
		// the destructors: macOS has one section for them all, which
		// machoFromELF fills in the order of their priorities.
		return &machoSection{seg: "__DATA", name: "__mod_init_func", flags: machoSecModInit, align: align}, true, nil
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
	return nil, false, fmt.Errorf("section '%s' is not written for macOS yet (GAST-158 has the assembler)", s.Name)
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
		"pure_instructions": machoSecPure, "no_toc": 0x40000000, "strip_static_syms": 0x20000000,
		"no_dead_strip": machoSecAttrNoDeadStip, "live_support": 0x08000000, "self_modifying_code": 0x04000000,
		"debug": machoSecAttrDebug,
	}
)

// machoSectionNamed reads the name that a program gives a section of macOS:
//
//	segment,section[,type[,attribute+attribute[,size of a stub]]]
//
// as "__DATA,__mine" or "__TEXT,__fast,regular,pure_instructions". What clang
// refuses is refused here in its words, and what it takes is taken as it
// takes it: a segment that is too long is cut, and attributes without a type
// before them say nothing. A section of a type that holds no bytes of the
// file, or that the linker fills itself, is not one that gaston puts a
// program's objects in.
func machoSectionNamed(spec string) (*machoSection, error) {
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
	sec := &machoSection{seg: seg[:min(len(seg), machoSecNameLen)], name: name}
	if typ == "" {
		// Nothing after the name counts then. One of the system's own
		// sections is of its type all the same.
		sec.flags = machoStandardSections[sec.seg+","+name]
		return sec, machoOwnSection(sec)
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
	case stub == "" && kind == machoSecSymbolStubs:
		return nil, errors.New(says + "of type 'symbol_stubs' requires a size specifier")
	case stub != "" && kind != machoSecSymbolStubs:
		return nil, errors.New(says + "cannot have a stub size specified because it does not have type 'symbol_stubs'")
	}
	return sec, machoOwnSection(sec)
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

// machoFromELF writes the object file obj, which the object writer made for
// the target of macOS, as Mach-O.
// attrs has what the program says of its symbols that ELF has no way to say:
// which of them a linker is to leave in though nothing refers to them.
func machoFromELF(obj []byte, attrs map[string]*SymbolAttrs) ([]byte, error) {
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
		sec, ok, err := machoSectionOf(s)
		if err != nil {
			return nil, err
		}
		if !ok || s.Size == 0 && !named[i] {
			continue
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
			strs := &machoSection{seg: "__TEXT", name: "__cstring", flags: machoSecCStrings, align: 1}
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
		m := &machoSym{name: machoName(s.Name)}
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
			m.typ, m.group = machoNUndf|machoNExt, 2
			if weak {
				m.desc = machoWeakRef
			}
		case elf.SHN_COMMON:
			// The size is the value, and the alignment, which ELF has there,
			// a power of two in the description.
			m.typ, m.group = machoNUndf|machoNExt, 2
			m.desc = uint16(bits.TrailingZeros64(max(s.Value, 1))) << 8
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
				m.desc = machoWeakDef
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
	}
	// The sections that the file holds no bytes of are the last ones.
	slices.SortStableFunc(sections, func(a, b *machoSection) int {
		switch {
		case a.data == nil && b.data != nil:
			return 1
		case b.data == nil && a.data != nil:
			return -1
		}
		return 0
	})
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
			if es := elfSyms[symIndex-1]; elf.ST_TYPE(es.Info) == elf.STT_SECTION {
				// A section and a distance into it: the place itself.
				if sym, err = symbolAt(int(es.Section), uint64(addend)); err != nil {
					return nil, err
				}
				addend = 0
			}
			if sym == nil {
				return nil, fmt.Errorf("the object file for macOS: %s names symbol %d, which has no name", rs.Name, symIndex)
			}
			sym.used = true

			r := machoReloc{addr: uint32(at), sym: sym, length: 2}
			instr := func(clear uint32) {
				w := binary.LittleEndian.Uint32(sec.data[at:])
				binary.LittleEndian.PutUint32(sec.data[at:], w&^clear)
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
				return nil, fmt.Errorf("%s in section %s%s is not written for macOS yet (GAST-158 has the assembler)",
					rtype, sec.seg, ","+sec.name)
			}
			if addend != 0 {
				if r.typ != machoRelBranch26 && r.typ != machoRelPage21 && r.typ != machoRelPageOff12 {
					return nil, fmt.Errorf("the object file for macOS: the address of %s is loaded with a distance of %d", sym.name, addend)
				}
				if addend != int64(int32(addend)<<(32-machoAddendBits)>>(32-machoAddendBits)) {
					return nil, fmt.Errorf("the object file for macOS: the distance %d from %s is too far for an instruction", addend, sym.name)
				}
				// It goes before the relocation that it belongs to.
				sec.relocs = append(sec.relocs, machoReloc{addr: r.addr, addend: int32(addend), length: 2, typ: machoRelAddend})
			}
			sec.relocs = append(sec.relocs, r)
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
	return machoWrite(sections, syms, groups), nil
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
		t.sec = &machoSection{seg: "__DATA", name: "__thread_vars", flags: machoSecTLVVariables, align: 8}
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

// machoVersion is a version as a load command has it: 13.4.1 is 0x000d0401.
func machoVersion(v osVersion) uint32 {
	return uint32(v.major)<<16 | uint32(v.minor)<<8 | uint32(v.patch)
}

// machoWrite lays the file out and writes it: the header, the load commands,
// the contents of the sections, their relocations, the symbols and the names
// of the symbols.
func machoWrite(sections []*machoSection, syms []*machoSym, groups [3]uint32) []byte {
	const headerLen, segmentLen, sectionLen, buildLen, symtabLen, dysymtabLen = 32, 72, 80, 24, 24, 80
	commandsLen := segmentLen + sectionLen*len(sections) + buildLen + symtabLen + dysymtabLen
	contents := uint64(headerLen + commandsLen)

	// The addresses: one section after the other, from 0.
	var addr, fileSize uint64
	for _, s := range sections {
		addr = (addr + uint64(s.align) - 1) &^ (uint64(s.align) - 1)
		s.addr = addr
		addr += s.size
		if s.data != nil {
			fileSize = addr
		}
	}
	relocOff := (contents + fileSize + 7) &^ 7
	symOff := relocOff
	for _, s := range sections {
		symOff += uint64(len(s.relocs)) * machoRelocLen
	}
	strOff := symOff + uint64(len(syms))*machoNlistLen

	names := []byte{0} // no name is at 0
	nameAt := make([]uint32, len(syms))
	for i, m := range syms {
		nameAt[i] = uint32(len(names))
		names = append(append(names, m.name...), 0)
	}
	for len(names)%8 != 0 {
		names = append(names, 0)
	}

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
	u32(machoMagic64, machoCPUArm64, 0, machoTypeObject, 4, uint32(commandsLen), 0, 0)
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
		u32(offset, uint32(bits.TrailingZeros(uint(s.align))), relocs, uint32(len(s.relocs)), s.flags, 0, 0, 0)
		at += uint64(len(s.relocs)) * machoRelocLen
	}
	// LC_BUILD_VERSION: the oldest system and the SDK whose headers were
	// read. Without an SDK that is said to be the one of the oldest system.
	sdk := macHeaders.version
	if sdk == (osVersion{}) {
		sdk = macosMin
	}
	u32(machoLCBuildVersion, buildLen, machoPlatformMacOS, machoVersion(macosMin), machoVersion(sdk), 0)
	// LC_SYMTAB
	u32(machoLCSymtab, symtabLen, uint32(symOff), uint32(len(syms)), uint32(strOff), uint32(len(names)))
	// LC_DYSYMTAB: the three groups, and nothing of what only a program has.
	u32(machoLCDysymtab, dysymtabLen, 0, groups[0], groups[0], groups[1], groups[0]+groups[1], groups[2])
	u32(make([]uint32, 12)...)

	for _, s := range sections {
		if s.data != nil {
			pad(contents + s.addr)
			out = append(out, s.data...)
		}
	}
	pad(relocOff)
	for _, s := range sections {
		// From the highest address down, as an assembler for macOS writes
		// them; an addend stays before the relocation that it belongs to.
		for i := len(s.relocs) - 1; i >= 0; i-- {
			first := i
			if i > 0 && s.relocs[i-1].typ == machoRelAddend {
				first = i - 1
			}
			for _, r := range s.relocs[first : i+1] {
				word := uint32(r.addend) & (1<<machoAddendBits - 1)
				if r.sym != nil {
					word = uint32(r.sym.index) | 1<<27 // r_extern
				}
				if r.pcrel {
					word |= 1 << 24
				}
				u32(r.addr, word|uint32(r.length)<<25|uint32(r.typ)<<28)
			}
			i = first
		}
	}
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
	return append(out, names...)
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
