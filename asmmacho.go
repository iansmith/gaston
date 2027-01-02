package main

import (
	"cmp"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"math/bits"
	"slices"
	"strings"
)

// asmmacho.go: the assembler for macOS (GAST-158).
//
// Assembly for macOS has the instructions of assembly for Linux and another
// dialect around them, that of Apple's assembler, which LLVM's has for the
// target and clang with it. This file is what gaston's assembler does
// otherwise when the target is macOS; the rest of it (asmfile.go and the files
// beside it) is the same for both.
//
//   - Sections are named by segment and section, "__TEXT,__text", with a type
//     and attributes behind the name, and have directives of their own: .text,
//     .data, .const, .cstring, .literal8, .zerofill and the others.
//   - A symbol is written as it is in the object file: a C name with its "_".
//     A label that begins with "L" is of the file only and is in no table of
//     symbols. What ELF says of a symbol with .type, .size, .hidden and .weak
//     has no place here; .private_extern, .weak_definition, .weak_reference
//     and .no_dead_strip say what Mach-O can say.
//   - An address is taken with name@PAGE and name@PAGEOFF, through the table
//     of addresses with name@GOTPAGE and name@GOTPAGEOFF, and that of the
//     descriptor of a thread-local variable with name@TLVPPAGE and
//     name@TLVPPAGEOFF. The operators of ELF (:lo12:, :got:) are errors.
//   - A macro without declared parameters has its arguments as $0, $1, ..., and
//     only a comma parts two arguments.
//
// The assembler still lays its sections out once, in the terms of the object
// writer, and macho.go writes them as Mach-O; what Mach-O has more is handed
// over as notes (machoNotes). Which symbol a relocation names is decided
// here, as LLVM decides it, because a linker for macOS may take a section
// apart at its symbols (.subsections_via_symbols):
//
//   - An atom is what lies from one label that a linker sees to the next. The
//     distance of two labels is a number for the assembler only inside one
//     atom, or in what a symbol is set to; elsewhere it is two relocations,
//     ARM64_RELOC_SUBTRACTOR and ARM64_RELOC_UNSIGNED.
//   - A relocation never names a local label. It names the label that begins
//     the atom, with the distance from it. In a section that a linker takes
//     apart by its contents (strings, literals), where a label begins no
//     atom, the local label is put into the table of symbols after all.
//   - So that every place has such a label, a file of assembly gets one at
//     the start of each section, ltmp0, ltmp1, ...
//
// The reference is clang 18: asmmacho_test.go compares the bytes of the
// object files.

// asmMac is what the assembler has for macOS.
type asmMac struct {
	file        bool          // the text is a file of assembly, not that of a C file
	began       []*asmSection // the sections, in the order the text came to them
	temps       int           // of the labels that begin a section
	inSet       int           // above 0 while the value that a symbol is set to is taken
	apart       bool          // no distance of two labels is a number: '@GOT' is in the statement
	subsections bool          // .subsections_via_symbols
	build       *machoBuild   // .build_version
	indirect    []asmIndirect // .indirect_symbol
	options     [][]string    // .linker_option
	regions     []*asmRegion  // .data_region
	hints       []asmHint     // .loh

	vectors map[asmVectorShape][]string // what vectorsUnsaid found, by the shape of the statement
}

// asmRegion is data among the instructions, from .data_region to
// .end_data_region.
type asmRegion struct {
	from, to asmLoc // to has no place until .end_data_region has come
	kind     uint16
	pos      asmPos
}

func (r *asmRegion) open() bool { return r.to.frag == nil }

// asmHint is .loh: the instructions at the labels are a group that a linker
// may shorten.
type asmHint struct {
	kind   uint64
	labels []*asmSym
	pos    asmPos
}

// asmIndirect is .indirect_symbol. The symbol is looked up at the end of the
// text: the directive does not give it its place among the symbols, as it
// does not for LLVM.
type asmIndirect struct {
	sec  *asmSection
	name string
}

// forMacOS makes a an assembler for macOS. The three sections that every
// assembler begins with are __TEXT,__text, __DATA,__data and __DATA,__bss.
func (a *assembler) forMacOS() {
	a.mac = &asmMac{}
	for _, sec := range a.sections {
		own := machoWriterSections[sec.name]
		sec.setMac(machoStandard(own[0], own[1]))
	}
}

// setMac says what the section is for macOS. The object writer is told what
// follows from it: whether the file holds its bytes, and whether an alignment
// is filled with instructions.
func (sec *asmSection) setMac(m machoSectionKind) {
	sec.mac, sec.typ, sec.flags = &m, elf.SHT_PROGBITS, elf.SHF_ALLOC
	if machoZeroType(m.flags) {
		sec.typ = elf.SHT_NOBITS
	}
	if m.flags&machoSecPure != 0 {
		sec.flags |= elf.SHF_EXECINSTR
	}
}

// macSection is the section of that segment and name, a new one of the type
// and attributes of m if there is none. The three that the object writer has
// itself are there from the start, so that the C code of a file and its
// assembly are in one.
func (a *assembler) macSection(m machoSectionKind) *asmSection {
	for _, sec := range a.sections {
		if sec.mac != nil && sec.mac.seg == m.seg && sec.mac.name == m.name {
			return sec
		}
	}
	sec := a.newSection(m.String())
	sec.setMac(m)
	return sec
}

// macSectionOf is sectionOf for macOS: a section that the C code names is one
// of macOS if its name says so (the section attribute), and any other is the
// object writer's own.
func (a *assembler) macSectionOf(sec *asmSection) {
	if !strings.Contains(sec.name, ",") {
		return
	}
	if m, err := machoSectionSpec(sec.name); err == nil {
		typ, flags := sec.typ, sec.flags
		sec.setMac(m.machoSectionKind)
		if !machoZeroType(m.flags) {
			sec.typ = typ
		}
		sec.flags |= flags
	}
}

// begin is called when the text comes to a section for the first time. A file
// of assembly gets a label there that a linker sees and no program has, as
// LLVM gives it: a relocation against a local label names it.
func (a *assembler) begin(sec *asmSection) {
	sec.began = true
	a.mac.began = append(a.mac.began, sec)
	if !a.mac.file {
		return
	}
	was := a.sec
	a.sec = sec
	name := fmt.Sprintf("ltmp%d", a.mac.temps)
	if a.label(0, name) == nil {
		a.symbol(name).pos = asmPos{} // it is not in the text
	}
	a.sec = was
	a.mac.temps++
}

// atomizable reports whether a linker takes the section apart at its symbols.
// One of strings or of literals it takes apart by what is in it.
func (sec *asmSection) atomizable() bool {
	m := sec.mac
	if m == nil {
		return true
	}
	if m.ofObjects() {
		return false
	}
	switch m.flags & machoSecTypeMask {
	case machoSecCStrings, machoSecLiteral4, machoSecLiteral8, machoSecLiteral16, machoSecLiteralPtrs,
		machoSecNonLazyPointers, machoSecLazyPointers, machoSecTLVPointers, machoSecModInit, machoSecModTerm, machoSecInterposing:
		return false
	}
	return true
}

// ofObjects reports whether the section is one of the two of Objective-C that
// LLVM does not take apart at their symbols though their type does not say
// so: the strings and the references to classes.
func (k *machoSectionKind) ofObjects() bool {
	return k.seg == "__DATA" && (k.name == "__cfstring" || k.name == "__objc_classrefs")
}

// ── atoms ───────────────────────────────────────────────────────────────────

// settle is called when every label has its place: it finds the labels that a
// linker sees, section by section in the order of their places, and puts the
// fixups in the order of theirs, in which the first relocation against a
// local label decides whether the label is in the table of symbols.
func (a *assembler) settle() {
	a.orderFrags()
	for _, sec := range a.sections {
		sec.atoms = nil
	}
	for _, s := range a.order {
		if s.kind == asmLabelSym && !s.isLocalName() && s.desc&machoAltEntry == 0 {
			sec := s.loc.frag.sec
			sec.atoms = append(sec.atoms, s)
		}
	}
	for _, sec := range a.sections {
		slices.SortStableFunc(sec.atoms, func(x, y *asmSym) int { return compareAsmPlaces(x.loc, x.seq, y.loc, y.seq) })
	}
	index := map[*asmSection]int{}
	for i, sec := range a.sections {
		index[sec] = len(a.mac.began) + i
	}
	for i, sec := range a.mac.began {
		index[sec] = i
	}
	slices.SortStableFunc(a.fixups, func(x, y *asmFixup) int {
		if c := cmp.Compare(index[x.loc.frag.sec], index[y.loc.frag.sec]); c != 0 {
			return c
		}
		return cmp.Compare(x.loc.address(), y.loc.address())
	})
}

// compareAsmPlaces orders two places of one section, and what is at one place
// by its number: a label of the C code, which has none, is before the text
// of a statement there.
func compareAsmPlaces(x asmLoc, xseq int, y asmLoc, yseq int) int {
	return cmp.Or(cmp.Compare(x.frag.order, y.frag.order), cmp.Compare(x.off, y.off), cmp.Compare(xseq, yseq))
}

// atomAt is the label that a linker sees at or before a place: the one that
// begins the atom which the place is in. nil if the section has none before
// it.
func (a *assembler) atomAt(loc asmLoc, seq int) *asmSym {
	atoms := loc.frag.sec.atoms
	i, found := slices.BinarySearchFunc(atoms, loc, func(s *asmSym, loc asmLoc) int { return compareAsmPlaces(s.loc, s.seq, loc, seq) })
	if found {
		return atoms[i]
	}
	if i == 0 {
		return nil
	}
	return atoms[i-1]
}

// sameAtom reports whether two labels of one section are in one atom, so that
// no linker changes their distance. It is asked at the end of the text.
func (s *asmSym) sameAtom(t *asmSym) bool {
	return s.asm.atomAt(s.loc, s.seq) == s.asm.atomAt(t.loc, t.seq)
}

// named is the symbol that a relocation against the label s names, which is
// *n bytes after it: s itself if a linker sees it, and else the label that
// begins its atom, with *n counted from there. In a section without atoms a
// local label is put into the table of symbols for it, as LLVM does. pointer
// says that the relocation is of an address of 8 bytes in data, which may name
// the section instead: then the result is nil.
func (a *assembler) named(s *asmSym, n *int64, pointer bool) (*asmSym, *asmError) {
	if s.kind != asmLabelSym {
		if s.isLocalName() {
			if s.anon {
				return nil, asmErrorf(0, "there is no label '%s' after this", strings.TrimSuffix(s.called, "f"))
			}
			return nil, asmErrorf(0, "the label '%s' is not defined: a name that begins with 'L' is of this file only", s.name)
		}
		return s, nil
	}
	if !s.isLocalName() {
		return s, nil
	}
	to := s.loc.frag.sec
	names := pointer && (to.mac == nil || to.mac.flags&machoSecTypeMask != machoSecCStrings && !to.mac.ofObjects())
	if (*n != 0 || !names) && !to.atomizable() && !s.anon {
		s.inReloc, s.keep = true, true
	}
	var atom *asmSym
	switch {
	case s.inReloc:
		atom = s
	case to.atomizable():
		if atom = a.atomAt(s.loc, s.seq); atom == nil && !a.mac.file {
			atom = a.sectionLabel(to)
		}
	}
	switch {
	case atom != nil:
		*n += int64(s.loc.address() - atom.loc.address())
		return atom, nil
	case !names:
		return nil, asmErrorf(0, "the relocation against the local label '%s' needs a symbol before it in section %s to name", s, to.name)
	}
	return nil, nil
}

// sectionLabel makes a label at the start of a section of a C file's
// assembly that has none before a local label: what a file of assembly has
// from the start (begin).
func (a *assembler) sectionLabel(sec *asmSection) *asmSym {
	s := a.symbol(fmt.Sprintf("ltmp%d", a.mac.temps))
	a.mac.temps++
	s.kind, s.loc, s.seq = asmLabelSym, asmLoc{frag: sec.subs[0].frags[0]}, -1
	sec.atoms = slices.Insert(sec.atoms, 0, s)
	return s
}

// ── relocations ─────────────────────────────────────────────────────────────

// completeMac does what a fixup in data asks for, for macOS.
func (a *assembler) completeMac(f *asmFixup) *asmError {
	sec := f.loc.frag.sec
	at := f.loc.address()
	if f.got {
		// The entry of the symbol is meant, and not the symbol: its
		// distance from a label is nothing that the assembler knows.
		a.mac.apart = true
	}
	v, state := f.expr.eval()
	a.mac.apart = false
	if state != asmEvalDone {
		return asmErrorf(0, "%s", f.expr.problem())
	}
	if v.isNumber() && !f.got {
		copy(sec.out.data[at:], a.integer(v.n, f.size))
		return nil
	}
	log2 := map[int]int{1: 0, 2: 1, 4: 2, 8: 3}[f.size]
	if 1<<log2 != f.size {
		return asmErrorf(0, "there is no relocation for the value of '%s' in %d bytes", f.expr, f.size)
	}
	rela := func(typ uint32, sym *asmSym, addend int64) {
		sec.out.relas = append(sec.out.relas, relRela{offset: at, typ: typ, sym: sym.object(), addend: addend})
	}
	if f.got {
		// The address of the symbol's entry in the table of addresses, or
		// the distance to it from this place.
		const sees = "'@GOT' is of a symbol that a linker sees, with nothing added"
		entry := v.add
		switch {
		case entry == nil || v.n != 0:
			return asmErrorf(0, sees)
		case entry.kind == asmLabelSym && entry.isLocalName():
			// For a local label LLVM names the symbol that begins its
			// atom, and the entry is that symbol's: the label has to
			// be where the symbol is. (clang takes one that is further
			// on, and the program then has the address of the symbol.)
			var n int64
			var err *asmError
			if entry, err = a.named(entry, &n, false); err != nil {
				return err
			}
			if n != 0 {
				return asmErrorf(0, sees+": '%s' is %d bytes after '%s'", v.add, n, entry)
			}
		case !a.namedByItself(entry):
			return asmErrorf(0, sees)
		}
		switch {
		case v.sub == nil && f.size == 8:
			rela(machRel(machoRelPointerToGot, 3), entry, 0)
		case v.sub != nil && f.size == 4 && v.sub.kind == asmLabelSym && v.sub.loc.frag.sec == sec && v.sub.loc.address() == at:
			// What LLVM leaves in the place: where the symbol is in its
			// section, if it is in this file, less where the place is in
			// its own.
			in := -int64(at)
			if v.add.kind == asmLabelSym {
				in += int64(v.add.loc.address())
			}
			rela(machRel(machoRelPointerToGot, 2), entry, in)
		default:
			return asmErrorf(0, "'@GOT' in data is the address of the entry in 8 bytes, or its distance from the place in 4: name@GOT - .")
		}
		return nil
	}
	if v.add == nil {
		return asmErrorf(0, "the value of '%s' cannot be a relocation", f.expr)
	}
	s, d := v.add.aliased()
	n := v.n + d
	if v.sub == nil {
		// In a section that is for a debugger by its attributes, as the
		// entries for the unwinder are, LLVM names the section of a label
		// and never a symbol: no symbol is looked for, which would keep
		// one that the file does not need.
		var base *asmSym
		if s.kind != asmLabelSym || sec.mac == nil || sec.mac.flags&machoSecAttrDebug == 0 {
			var err *asmError
			if base, err = a.named(s, &n, f.size == 8); err != nil {
				return err
			}
		}
		if base != nil {
			rela(machRel(machoRelUnsigned, log2), base, n)
		} else {
			// The section and the place in it, which macho.go makes the
			// address of.
			to := s.loc.frag.sec
			sec.out.relas = append(sec.out.relas, relRela{offset: at, typ: machRel(machoRelUnsigned, log2) | rMachLocal,
				section: to.out, addend: int64(s.loc.address()) + n})
		}
		return nil
	}
	// A difference: the symbol that is taken away, then the other. Each is
	// named by the label that begins its atom.
	t, d := v.sub.aliased()
	n -= d
	var bases [2]*asmSym
	for i, sym := range []*asmSym{s, t} {
		switch {
		case sym.kind != asmLabelSym:
			if sym.isLocalName() {
				return asmErrorf(0, "the label '%s' is not defined: a name that begins with 'L' is of this file only", sym)
			}
			bases[i] = sym
		case !sym.isLocalName() || sym.inReloc:
			bases[i] = sym
		case sym.loc.frag.sec.atomizable():
			// The assembly of a C file has no label at the start of a
			// section until one is needed, as in named.
			if bases[i] = a.atomAt(sym.loc, sym.seq); bases[i] == nil && !a.mac.file {
				bases[i] = a.sectionLabel(sym.loc.frag.sec)
			}
		}
		if bases[i] == nil {
			return asmErrorf(0, "the difference with the local label '%s' needs a symbol before it in its section to name", sym)
		}
		if b := bases[i]; b != sym {
			d := int64(sym.loc.address() - b.loc.address()) // both are labels
			if i == 1 {
				d = -d
			}
			n += d
		}
	}
	if bases[0] == bases[1] {
		return asmErrorf(0, "the value of '%s' is a difference inside what '%s' begins, and no number here", f.expr, bases[0])
	}
	rela(machRel(machoRelSubtractor, log2), bases[1], 0)
	rela(machRel(machoRelUnsigned, log2), bases[0], n)
	return nil
}

// aliased is the symbol that a relocation against s is about, and a distance
// from it: s itself, unless its name is of this file only or it is set to a
// symbol that this file does not define. A name that a linker sees stands in
// a relocation though it is set to another, as LLVM has it.
func (s *asmSym) aliased() (*asmSym, int64) {
	b, n := s.base()
	if b != s && !s.isLocalName() && b.kind == asmLabelSym {
		return s, 0
	}
	return b, n
}

// machoDesc is what the table of symbols says of s in n_desc. LLVM writes
// for a symbol that is set to another one what it says of that one; a symbol
// that is set with a directive, and not with '=', may not be stripped; and
// one set to a place after a symbol is an entry into what that begins.
func (s *asmSym) machoDesc() uint16 {
	desc := s.desc
	for i := 0; s.kind == asmExprSym && i < 100; i++ {
		v, state := s.set()
		if state != asmEvalDone {
			break
		}
		if v.add != nil && v.sub == nil && v.n == 0 && v.add != s {
			s = v.add
			desc = s.desc
			continue
		}
		if s.directive {
			desc |= machoNoDeadStrip
		}
		if v.add != nil && v.sub == nil {
			desc |= machoAltEntry
		}
		break
	}
	return desc
}

// macSetter is .set, .equ and .equiv for macOS.
func macSetter(once bool) asmDirective {
	set := setter(once)
	return func(a *assembler, s *asmScanner) *asmError {
		t := *s
		t.skip()
		name, _ := t.symbolName()
		if err := set(a, s); err != nil {
			return err
		}
		a.symbol(name).directive = true
		return nil
	}
}

// namedByItself reports whether a relocation against s names s: a symbol that
// a linker sees.
func (a *assembler) namedByItself(s *asmSym) bool {
	b, d := s.base()
	return b == s && d == 0 && !s.isLocalName() && s.kind != asmExprSym
}

// relocateMac is relocate for macOS: it applies the relocation fix to the
// instruction word of the fixup f, if the assembler knows the distance, or
// puts it into the object.
func (a *assembler) relocateMac(f *asmFixup, word uint32, fix asmFix) (uint32, *asmError) {
	sec, at := f.loc.frag.sec, f.loc.address()
	if fix.val.sub != nil {
		return word, asmErrorf(0, "the difference of two symbols cannot be a relocation")
	}
	near := arm64Link{}.classify(fix.rtype).near
	if fix.val.add == nil {
		if near {
			word, bad := relocInsn(word, fix.rtype, 0, uint64(fix.val.n))
			if bad != nil {
				return word, asmErrorf(0, "%s", bad)
			}
			return word, nil
		}
		return word, asmErrorf(0, "'%s' is of a symbol, and this is the number %d", asmRelName(fix.operator), fix.val.n)
	}
	s, d := fix.val.add.aliased()
	n := fix.val.n + d
	label, _ := s.base()
	if label.kind == asmExprSym {
		return word, asmErrorf(0, "the value of '%s' is not an address", s)
	}
	// A distance inside a section is the assembler's to set, unless a linker
	// may move the two apart or take another definition of the symbol. With
	// a local label it does neither. For the rest a file of assembly is as
	// LLVM has it: every distance in a section is set, and where the file
	// says that its sections may be cut, those inside what one symbol
	// begins. In the assembly of a C file only the distance to a symbol of
	// this file alone is set, as in the C code and as for Linux: a weak
	// function is to be the one that the linker takes.
	if loc, off, ok := s.place(); near && ok && loc.frag.sec == sec {
		fixed := s.isLocalName()
		switch {
		case fixed:
		case !a.mac.file:
			fixed = s.binding() == elf.STB_LOCAL
		case a.mac.subsections:
			fixed = a.atomAt(f.loc, f.seq) == a.atomAt(label.loc, label.seq)
		default:
			fixed = true
		}
		if fixed {
			word, err := relocInsn(word, fix.rtype, at, loc.address()+uint64(off+n))
			if err != nil {
				return word, asmErrorf(0, "%s", err)
			}
			return word, nil
		}
	}
	table := false // the relocation is to an entry of a table, which has no distance
	switch fix.rtype {
	case rAArch64Call26, rAArch64Jump26:
	case rAArch64CondBr19, rAArch64TstBr14:
		return word, asmErrorf(0, "a conditional branch to '%s': it reaches a label that the assembler places itself, "+
			"and an object file of macOS has no relocation for another", s)
	case rAArch64LdPrelLo19, rAArch64AdrPrelLo21:
		return word, asmErrorf(0, "'%s' is not a label that the assembler places itself, and an object file of macOS has no "+
			"relocation for its distance: its address is taken with adrp and %s@PAGE, then %s@PAGEOFF", s, s, s)
	case rAArch64AdrPrelPgHi21:
		if fix.operator == "" {
			return word, asmErrorf(0, "the page of '%s' is written %s@PAGE for macOS, or %s@GOTPAGE", s, s, s)
		}
	case rAArch64AddAbsLo12NC, rAArch64Ldst8AbsLo12NC, rAArch64Ldst16AbsLo12NC, rAArch64Ldst32AbsLo12NC, rAArch64Ldst64AbsLo12NC,
		rAArch64Ldst128AbsLo12NC:
	case rAArch64AdrGotPage, rAArch64Ld64GotLo12NC, rThreadVarPage21, rThreadVarPageOff12:
		table = true
	default:
		return word, asmErrorf(0, "an object file of macOS has no relocation for this operand")
	}
	base, err := a.named(s, &n, false)
	if err != nil {
		return word, err
	}
	if table && n != 0 {
		return word, asmErrorf(0, "'%s' is of a symbol that a linker sees, with nothing added: '%s' is %d bytes after '%s'",
			asmRelName(fix.operator), fix.val.add, n, base)
	}
	if !machoAddendFits(n) {
		return word, asmErrorf(0, "the distance %d from '%s' is too far for a relocation of macOS", n, base)
	}
	sec.out.relas = append(sec.out.relas, relRela{offset: at, typ: fix.rtype, sym: base.object(), addend: n})
	return word, nil
}

// machoNotes is what the text says of its object file in the terms of Mach-O.
func (a *assembler) machoNotes() *machoNotes {
	m := a.mac
	notes := &machoNotes{file: m.file, subsections: m.subsections, build: m.build, options: m.options,
		symbols: map[string]machoNoteSymbol{}}
	for _, sec := range m.began {
		kind := *sec.mac
		if sec.code {
			kind.flags |= machoSecHasCode
		}
		notes.sections = append(notes.sections, machoNoteSection{elf: sec.name, machoSectionKind: kind})
	}
	for _, s := range a.order {
		if desc := s.machoDesc(); desc != 0 || s.listed {
			notes.symbols[s.objectName()] = machoNoteSymbol{desc: desc, listed: s.listed}
		}
	}
	for _, e := range m.indirect {
		notes.indirect = append(notes.indirect, machoIndirect{section: e.sec.name, symbol: a.symbol(e.name).objectName()})
	}
	for _, r := range m.regions {
		notes.regions = append(notes.regions, machoRegion{at: machoPlace{r.from.frag.sec.name, r.from.address()},
			length: r.to.address() - r.from.address(), kind: r.kind})
	}
	for _, h := range m.hints {
		hint := machoHint{kind: h.kind}
		for _, l := range h.labels {
			hint.at = append(hint.at, machoPlace{l.loc.frag.sec.name, l.loc.address()})
		}
		notes.hints = append(notes.hints, hint)
	}
	return notes
}

// finishMac is what the end of the text asks of the directives of macOS.
func (a *assembler) finishMac() {
	for _, e := range a.mac.indirect {
		a.symbol(e.name).listed = true
	}
	// What a symbol is set to is in the table of symbols though nothing else
	// names it, so that a linker looks for it: LLVM writes it there,
	// undefined, beside an indirect symbol of the first name, which is not
	// written here and which no other file sees.
	for _, s := range a.order {
		switch b, _ := s.base(); {
		case b == s || b.kind != asmUndefined:
		case b.isLocalName():
			a.report(s.pos, false, "'%s' is set to the label '%s', which is not defined: such a label is of this file only", s, b)
		default:
			b.listed = true
		}
	}
	for _, r := range a.mac.regions {
		switch {
		case r.open():
			a.report(r.pos, false, "this .data_region has no .end_data_region")
		case r.to.frag.sec != r.from.frag.sec:
			a.report(r.pos, false, "this .data_region ends in another section, %s", r.to.frag.sec.mac)
		case r.to.address()-r.from.address() > 0xFFFF:
			a.report(r.pos, false, "this .data_region has %d bytes, and the table of them counts to 65535", r.to.address()-r.from.address())
		}
	}
	for _, h := range a.mac.hints {
		for _, l := range h.labels {
			if l.kind != asmLabelSym {
				a.report(h.pos, false, "'%s' of .loh is not a label of this file", l)
			}
		}
	}
}

// ── directives ──────────────────────────────────────────────────────────────

// asmMacDirectives are the directives of an assembler for macOS: those of
// asmDirectives that it has too, and its own.
var asmMacDirectives map[string]asmDirective

// asmELFOnly are directives that ELF has and Mach-O has no place for, with why.
// LLVM's assembler does not know them for this target either.
var asmELFOnly = map[string]string{
	".type":        "a symbol of macOS has no type",
	".size":        "a symbol of macOS has no size",
	".hidden":      "for macOS a symbol that only the files of one program see is declared with .private_extern",
	".internal":    "for macOS a symbol that only the files of one program see is declared with .private_extern",
	".protected":   "macOS has no protected symbols",
	".weak":        "for macOS a weak symbol is declared with .weak_definition where it is defined and with .weak_reference where it is used",
	".weakref":     "for macOS a symbol that may be missing is declared with .weak_reference",
	".local":       "for macOS a symbol is local unless .globl names it",
	".subsection":  "a section of macOS has no subsections",
	".symver":      "macOS has no versions of symbols",
	".variant_pcs": "macOS has no other calling convention to mark",
	".tlsdesccall": "a thread-local variable of macOS is reached with name@TLVPPAGE and name@TLVPPAGEOFF",
	".tlsdescldr":  "a thread-local variable of macOS is reached with name@TLVPPAGE and name@TLVPPAGEOFF",
	".tlsdescadd":  "a thread-local variable of macOS is reached with name@TLVPPAGE and name@TLVPPAGEOFF",
	".reloc":       "the relocations that it names are those of ELF",
	".common":      "for macOS it is written .comm",
	".string8":     "for macOS it is written .asciz", ".string16": "for macOS it is written with .short for each character",
	".string32": "for macOS it is written with .long for each character", ".string64": "for macOS it is written with .quad for each character",
	".vtable_entry": "it is of ELF", ".altmacro": "it is not supported", ".noaltmacro": "it is not supported",
	".title": "it is of the listing of GNU as", ".sbttl": "it is of the listing of GNU as", ".list": "it is of the listing of GNU as",
	".nolist": "it is of the listing of GNU as", ".eject": "it is of the listing of GNU as", ".psize": "it is of the listing of GNU as",
	".even": "for macOS it is written .p2align 1", ".print": "it is of GNU as",
}

// asmLinkersOwn is why the sections of lazy pointers and of stubs are not
// written into.
const asmLinkersOwn = "the lazy pointers and the stubs of a program for arm64 are the linker's to make"

// asmMacNotYet are directives of an assembler for macOS that gaston's does not
// do, with why.
var asmMacNotYet = map[string]string{
	".macosx_version_min":  "gaston writes LC_BUILD_VERSION and not the older LC_VERSION_MIN_MACOSX: write .build_version macos, 13, 0",
	".ios_version_min":     "gaston makes object files for macOS only",
	".tvos_version_min":    "gaston makes object files for macOS only",
	".watchos_version_min": "gaston makes object files for macOS only",
	".lazy_symbol_pointer": asmLinkersOwn,
	".symbol_stub":         asmLinkersOwn,
	".picsymbol_stub":      asmLinkersOwn,
	".secure_log_unique":   "gaston keeps no log of the assembly",
	".secure_log_reset":    "gaston keeps no log of the assembly",
	".bundle_align_mode":   "it is of Native Client",
	".cv_file":             "gaston writes no debugging information of this kind, which is of Windows", ".cv_loc": "gaston writes no debugging information of this kind, which is of Windows",
}

func init() {
	asmMacDirectives = map[string]asmDirective{}
	// What means the same for both systems.
	for _, name := range []string{
		".pushsection", ".popsection", ".previous", ".extern",
		".align", ".p2align", ".p2alignw", ".p2alignl", ".balign", ".balignw", ".balignl", ".org",
		".byte", ".hword", ".short", ".2byte", ".word", ".long", ".int", ".4byte", ".xword", ".dword", ".quad", ".8byte", ".octa",
		".float", ".single", ".double", ".uleb128", ".sleb128", ".ascii", ".asciz", ".string",
		".zero", ".skip", ".space", ".fill", ".inst", ".ltorg", ".pool", ".unreq",
		".arch", ".arch_extension", ".file", ".loc", ".line",
		".macro", ".purgem", ".exitm", ".endm", ".endr", ".rept", ".irp", ".irpc",
		".include", ".incbin", ".err", ".error", ".warning", ".end", ".abort",
	} {
		asmMacDirectives[name] = asmDirectives[name]
		if d := arm64Directives[name]; d != nil {
			asmMacDirectives[name] = d
		}
	}
	for name, d := range arm64Directives {
		if strings.HasPrefix(name, ".cfi_") {
			asmMacDirectives[name] = d
		}
	}
	for name, d := range asmCFIDirectives {
		asmMacDirectives[name] = func(a *assembler, s *asmScanner) *asmError {
			// The compiler describes the enclosing C function. A second
			// entry inside it would cover the rest of that function.
			if a.statements > 0 {
				return nil
			}
			return d(a, s)
		}
	}
	for name, d := range map[string]asmDirective{
		".section": (*assembler).directiveSection,
		".cpu":     archDirective("cpu", asmCPUs+asmAppleCPUs),
		".set":     macSetter(false), ".equ": macSetter(false), ".equiv": macSetter(true),
		".text": macSwitch("__TEXT", "__text", 0), ".data": macSwitch("__DATA", "__data", 0),
		".bss": macSwitch("__DATA", "__bss", 0), ".const": macSwitch("__TEXT", "__const", 0),
		".const_data": macSwitch("__DATA", "__const", 0), ".static_data": macSwitch("__DATA", "__static_data", 0),
		".static_const": macSwitch("__TEXT", "__static_const", 0), ".cstring": macSwitch("__TEXT", "__cstring", 0),
		".literal4": macSwitch("__TEXT", "__literal4", 4), ".literal8": macSwitch("__TEXT", "__literal8", 8),
		".literal16":     macSwitch("__TEXT", "__literal16", 16),
		".mod_init_func": macSwitch("__DATA", "__mod_init_func", 4),
		".mod_term_func": macSwitch("__DATA", "__mod_term_func", 4),
		".constructor":   macSwitch("__TEXT", "__constructor", 0), ".destructor": macSwitch("__TEXT", "__destructor", 0),
		".dyld": macSwitch("__DATA", "__dyld", 0), ".tdata": macSwitch("__DATA", "__thread_data", 0),
		".tlv":                     macSwitch("__DATA", "__thread_vars", 0),
		".thread_init_func":        macSwitch("__DATA", "__thread_init", 0),
		".non_lazy_symbol_pointer": macSwitch("__DATA", "__nl_symbol_ptr", 4),
		".zerofill":                (*assembler).directiveZerofill,
		// A thread-local variable that begins as zeros, and a symbol of the
		// file in __DATA,__bss.
		".tbss": macZeros("__DATA", "__thread_bss"), ".lcomm": macZeros("__DATA", "__bss"),
		".comm": (*assembler).directiveMacComm,

		".globl": macSymbols(func(s *asmSym) { s.bind, s.bound = elf.STB_GLOBAL, true }),
		".private_extern": macSymbols(func(s *asmSym) {
			s.bind, s.bound, s.other = elf.STB_GLOBAL, true, s.other&^3|byte(elf.STV_HIDDEN)
		}),
		".weak_definition": macSymbols(func(s *asmSym) { s.desc |= machoWeakDef }),
		".weak_reference": macSymbols(func(s *asmSym) {
			if s.kind == asmUndefined {
				s.desc |= machoWeakRef
			}
		}),
		".weak_def_can_be_hidden": macSymbols(func(s *asmSym) { s.desc |= machoWeakDef | machoWeakRef }),
		".no_dead_strip":          macSymbols(func(s *asmSym) { s.desc |= machoNoDeadStrip }),
		".reference":              macSymbols(func(s *asmSym) { s.desc |= machoNoDeadStrip }),
		".lazy_reference": macSymbols(func(s *asmSym) {
			if s.desc |= machoNoDeadStrip; s.kind == asmUndefined {
				s.desc |= 1 // REFERENCE_FLAG_UNDEFINED_LAZY
			}
		}),
		".symbol_resolver": macSymbols(func(s *asmSym) { s.desc |= machoSymbolResolver }),
		".alt_entry":       (*assembler).directiveAltEntry,
		".desc":            (*assembler).directiveDesc,
		".indirect_symbol": (*assembler).directiveIndirect,

		".subsections_via_symbols": func(a *assembler, s *asmScanner) *asmError {
			// In a C file the directive has nothing to do: the code that
			// gaston generates holds only in one piece (macho.go), so the
			// object file does not say that it may be cut.
			a.mac.subsections = a.mac.file
			return s.end()
		},
		".build_version": (*assembler).directiveBuildVersion,
		".linker_option": (*assembler).directiveLinkerOption,
		".data_region":   (*assembler).directiveDataRegion, ".end_data_region": (*assembler).directiveEndDataRegion,
		".loh": (*assembler).directiveLOH,
		// LLVM's assembler reads it and does nothing with it either.
		".ident": func(a *assembler, s *asmScanner) *asmError {
			_, err := s.quoted()
			if err != nil {
				return err
			}
			return s.end()
		},
		".endmacro": asmDirectives[".endm"],
	} {
		asmMacDirectives[name] = d
	}
	asmMacDirectives[".global"] = asmMacDirectives[".globl"]
}

// unknownDirective is the error for a directive that the assembler does not
// have for the target.
func (a *assembler) unknownDirective(at int, name string) *asmError {
	if a.mac != nil {
		if why, ok := asmELFOnly[name]; ok {
			return asmErrorf(at, "'%s' is a directive for ELF: %s", name, why)
		}
		if why, ok := asmMacNotYet[name]; ok {
			return asmErrorf(at, "'%s' is not supported: %s", name, why)
		}
	}
	return asmErrorf(at, "unknown directive '%s'", name)
}

// macSwitch is a directive that names a section by itself, as .cstring.
// Some align what follows.
func macSwitch(seg, name string, align uint64) asmDirective {
	return func(a *assembler, s *asmScanner) *asmError {
		if err := s.end(); err != nil {
			return err
		}
		a.enter(a.macSection(machoStandard(seg, name)), 0)
		if align > 1 {
			a.align(align, 0, nil)
		}
		return nil
	}
}

// macSectionOperands reads what follows .section and returns the section:
//
//	segment,section[,type[,attribute+attribute[,size of a stub]]]
//
// A section that is there already keeps what it began with, as with LLVM's
// assembler; the text is told if it says something else.
func (a *assembler) macSectionOperands(s *asmScanner) (*asmSection, *asmError) {
	s.skip()
	at := s.pos
	spec := strings.TrimSpace(s.src[s.pos:])
	s.pos = len(s.src)
	if strings.HasPrefix(spec, ".") || strings.Contains(spec, `"`) {
		return nil, asmErrorf(at, "a section of macOS is named by its segment and its own name, as __DATA,__mine, "+
			"with its type and attributes after them; '%s' is how ELF names one", spec)
	}
	m, err := machoSectionSpec(spec)
	if err != nil {
		return nil, asmErrorf(at, "%s", err)
	}
	sec := a.macSection(m.machoSectionKind)
	if typed := len(strings.Split(spec, ",")) > 2; typed && (sec.mac.flags != m.flags || sec.mac.stub != m.stub) {
		a.warn("section %s keeps the type and the attributes that it began with", sec.mac)
	}
	return sec, nil
}

// macSymbols is a directive that says something of each symbol of a list.
func macSymbols(f func(s *asmSym)) asmDirective {
	return func(a *assembler, s *asmScanner) *asmError {
		return a.eachSymbol(s, func(sym *asmSym) {
			f(sym)
			sym.listed = true
		})
	}
}

// directiveAltEntry is .alt_entry: the label is one more name inside what the
// label before it begins, and a linker does not cut there.
func (a *assembler) directiveAltEntry(s *asmScanner) *asmError {
	s.skip()
	at := s.pos
	name, err := s.symbolName()
	if err != nil {
		return err
	}
	sym := a.symbol(name)
	if sym.kind != asmUndefined {
		return asmErrorf(at, ".alt_entry must come before the label '%s'", name)
	}
	sym.desc |= machoAltEntry
	sym.listed = true
	return s.end()
}

// directiveDesc is .desc name, value: the description of the symbol as a number.
func (a *assembler) directiveDesc(s *asmScanner) *asmError {
	s.skip()
	name, err := s.symbolName()
	if err != nil {
		return err
	}
	if !s.accept(',') {
		return s.unexpected()
	}
	n, err := s.constant()
	if err != nil {
		return err
	}
	sym := a.symbol(name)
	sym.desc, sym.listed = uint16(n), true
	return s.end()
}

// directiveIndirect is .indirect_symbol: the pointer that follows, in a
// section of pointers which a linker fills, is that of the symbol.
func (a *assembler) directiveIndirect(s *asmScanner) *asmError {
	s.skip()
	at := s.pos
	name, err := s.symbolName()
	if err != nil {
		return err
	}
	switch a.sec.mac.flags & machoSecTypeMask {
	case machoSecNonLazyPointers, machoSecTLVPointers:
	case machoSecLazyPointers, machoSecSymbolStubs:
		return asmErrorf(at, "%s", asmLinkersOwn)
	default:
		return asmErrorf(at, "the indirect symbol '%s' is not in a section of pointers: %s is of another type", name, a.sec.mac)
	}
	if strings.HasPrefix(name, a.local) {
		return asmErrorf(at, "the indirect symbol '%s' is a local label, which is in no table of symbols", name)
	}
	a.mac.indirect = append(a.mac.indirect, asmIndirect{sec: a.sec, name: name})
	return s.end()
}

// directiveBuildVersion is .build_version macos, 13, 0 [sdk_version 14, 0]: the
// system that the object file says it is for, in place of the command's.
func (a *assembler) directiveBuildVersion(s *asmScanner) *asmError {
	at := s.pos
	if platform := s.word(); platform != "macos" {
		return asmErrorf(at, "the platform '%s': gaston makes object files for macos only", platform)
	}
	// version reads the two or three numbers of a version. Each has a comma
	// before it, but for the first one after a word.
	version := func(comma bool) (osVersion, *asmError) {
		var v osVersion
		for i, part := range []*int{&v.major, &v.minor, &v.patch} {
			if (i > 0 || comma) && !s.accept(',') {
				if i < 2 {
					return v, s.unexpected()
				}
				break
			}
			at := s.pos
			n, err := s.constant()
			if err != nil {
				return v, err
			}
			if n < 0 || n > 255 && i > 0 || n > 65535 {
				return v, asmErrorf(at, "%d is no part of a version", n)
			}
			*part = int(n)
		}
		return v, nil
	}
	b := &machoBuild{}
	var err *asmError
	if b.minOS, err = version(true); err != nil {
		return err
	}
	if s.peek() != 0 {
		at := s.pos
		if word := s.word(); word != "sdk_version" {
			return asmErrorf(at, "'sdk_version' is expected")
		}
		if b.sdk, err = version(false); err != nil {
			return err
		}
	}
	if a.mac.build != nil && a.mac.file {
		a.warn("this .build_version takes the place of the one before it")
	}
	a.mac.build = b
	return s.end()
}

// directiveLinkerOption is .linker_option "-lz": what the object file asks of
// the linker that links it.
func (a *assembler) directiveLinkerOption(s *asmScanner) *asmError {
	var option []string
	for {
		text, err := s.quoted()
		if err != nil {
			return err
		}
		option = append(option, text)
		if !s.accept(',') {
			break
		}
	}
	a.mac.options = append(a.mac.options, option)
	return s.end()
}

// asmAppleCPUs are the processors of Apple that .cpu may name.
const asmAppleCPUs = "cyclone apple-a7 apple-a8 apple-a9 apple-a10 apple-a11 apple-a12 apple-a13 apple-a14 apple-a15 apple-a16 apple-a17 " +
	"apple-m1 apple-m2 apple-m3 apple-m4 apple-s4 apple-s5 apple-latest "

// bareVectors finds the vector registers of the operands text that are
// written without what they are vectors of, as v3 and not v3.2d, and returns
// where each ends. Such a word is a register where it is an operand by itself
// or one of a list in braces. Anywhere else it is a symbol or a part of one:
// in a name (_f.v1), in an expression, before "@", behind "=", and where the
// instruction has a label. label says whether the operand of that number,
// counted from 0, is one.
func bareVectors(text string, label func(operand int) bool) (ends []int) {
	// before is what stands before the word, blanks apart, and inside counts
	// the brackets that are open; in braces the text is a list of registers.
	operand, before, inside, list := 0, byte(','), 0, false
	for i := 0; i < len(text); i++ {
		c := text[i]
		if isAsmBlank(c) {
			continue
		}
		if !isAsmWord(c) {
			switch c {
			case '{', '}':
				list = c == '{'
			case '[':
				inside++
			case ']':
				inside--
			case ',':
				if !list && inside == 0 {
					operand++
				}
			}
			before = c
			continue
		}
		start := i
		for i+1 < len(text) && isAsmWord(text[i+1]) {
			i++
		}
		end, was := i+1, before
		before = c
		if n, ok := asmRegNumber(text[start+1 : end]); !ok || n > 31 || text[start]|0x20 != 'v' {
			continue
		}
		after := byte(',')
		if rest := strings.TrimLeft(text[end:], " \t"); rest != "" {
			after = rest[0]
		}
		switch {
		case list:
			if (was == '{' || was == ',' || was == '-') && (after == '}' || after == ',' || after == '-') {
				ends = append(ends, end)
			}
		case was == ',' && inside == 0 && (after == ',' || after == '[') && !label(operand):
			ends = append(ends, end)
		}
	}
	return ends
}

// What a vector may be of and what one element may be, in the order in which
// vectorsUnsaid tries them.
var (
	asmVectorsOf  = []string{"8b", "16b", "4h", "8h", "2s", "4s", "1d", "2d", "1q"}
	asmElementsOf = []string{"b", "h", "s", "d"}
)

// asmVectorShape is what vectorsUnsaid found once and looks up from then on:
// an instruction as it is named, with so many vectors, of which those of the
// bits of lanes are one element.
type asmVectorShape struct {
	name     string
	vectors  int
	elements uint
}

// vectorsUnsaid does an instruction on vectors that is written as Apple
// writes it, and as clang writes it for macOS: what the vectors are of is
// said once, behind the name, or not at all, and not with each register.
//
//	sshll.2d v0, v1, #0      for    sshll v0.2d, v1.2s, #0
//	mov.d    x8, v0[1]       for    mov x8, v0.d[1]
//	mov      d0, v0[1]       for    mov d0, v0.d[1]
//	ld1.16b  { v0, v1 }, [x0]
//
// The suffix is of the first vector, and where the instruction makes wider
// or narrower elements the others follow from it: they are whatever the
// instruction can be encoded with, which the table of instructions knows.
// What was found for one statement is tried first for the next of its shape.
// done is false if the statement is not written so.
func (a *assembler) vectorsUnsaid(s *asmScanner, at int, name string) (done bool, err *asmError) {
	base, suffix := name, ""
	if asmTable()[name] == nil {
		var cut bool
		if base, suffix, cut = strings.Cut(name, "."); !cut || asmTable()[base] == nil ||
			!slices.Contains(asmVectorsOf, suffix) && !slices.Contains(asmElementsOf, suffix) {
			return false, nil
		}
	}
	rest := s.src[s.pos:]
	ends := bareVectors(rest, func(operand int) bool {
		return asmOperandForms()[asmOperandAt{base, operand}]&asmFormLabel != 0
	})
	if suffix == "" && len(ends) == 0 {
		return false, nil
	}
	// Whether one element of each is meant.
	shape := asmVectorShape{name: name, vectors: len(ends)}
	lanes := make([]bool, len(ends))
	for i, end := range ends {
		after := strings.TrimLeft(rest[end:], " \t")
		lanes[i] = strings.HasPrefix(after, "[") || strings.HasPrefix(after, "}") && strings.HasPrefix(strings.TrimLeft(after[1:], " \t"), "[")
		if lanes[i] && i < bits.UintSize {
			shape.elements |= 1 << i
		}
	}
	// try assembles the instruction with the vectors as said.
	try := func(of []string) (bool, *asmError) {
		var text strings.Builder
		text.Grow(len(s.src) + 4*len(ends))
		text.WriteString(s.src[:s.pos])
		from := 0
		for i, end := range ends {
			text.WriteString(rest[from:end])
			text.WriteByte('.')
			text.WriteString(of[i])
			from = end
		}
		text.WriteString(rest[from:])
		t := &asmScanner{src: text.String(), pos: s.pos, asm: a}
		inst, err := t.instruction(at, base)
		if err != nil {
			return false, nil
		}
		if !inst.pending() {
			if _, _, err := encodeAsm(inst); err != nil {
				return false, nil
			}
		}
		a.mac.vectors[shape] = slices.Clone(of)
		return true, a.instruction(at, &arm64Insn{inst, inst.ops})
	}
	if a.mac.vectors == nil {
		a.mac.vectors = map[asmVectorShape][]string{}
	}
	if of, ok := a.mac.vectors[shape]; ok {
		if ok, err := try(slices.Clone(of)); ok {
			return true, err
		}
	}
	// All alike first, which is what most instructions have.
	of := make([]string, len(ends))
	if suffix != "" {
		for i := range of {
			if of[i] = suffix; lanes[i] {
				of[i] = strings.TrimLeft(suffix, "0123456789")
			}
		}
		if ok, err := try(of); ok {
			return true, err
		}
	}
	// Then the first as said and the others as the instruction has them.
	var search func(i int) (bool, *asmError)
	search = func(i int) (bool, *asmError) {
		if i == len(of) {
			return try(of)
		}
		choice := asmVectorsOf
		if lanes[i] {
			choice = asmElementsOf
		}
		for _, c := range choice {
			of[i] = c
			if ok, err := search(i + 1); ok {
				return ok, err
			}
		}
		return false, nil
	}
	first := 1
	if suffix == "" {
		first = 0
	}
	if len(of) > first && len(of) <= 4 {
		if ok, err := search(first); ok {
			return true, err
		}
	}
	if suffix == "" {
		return false, nil // the statement says itself what is wrong with it
	}
	return true, asmErrorf(at, "'%s': these operands are not supported", name)
}

// moveForLoad makes of ldr Rd, =number the move that loads the number, if one
// instruction can: LLVM does, and puts into the pool only what needs it.
func (a *assembler) moveForLoad(inst *asmInst) bool {
	reg, lit := inst.ops[0], inst.ops[1]
	if inst.name != "ldr" || reg.kind != opndReg || lit.expr == nil || lit.expr.op != "" {
		return false
	}
	n, shift, most := uint64(lit.expr.n), 0, 16
	if reg.wide {
		most = 48
	}
	for n > 0xFFFF && bits.TrailingZeros64(n) >= 16 {
		n, shift = n>>16, shift+16
	}
	if n > 0xFFFF || shift > most {
		return false
	}
	inst.name = "movz"
	inst.ops[1] = asmOpnd{pos: lit.pos, kind: opndImm, imm: int64(n)}
	if shift != 0 {
		inst.ops = append(inst.ops, asmOpnd{pos: lit.pos, kind: opndShift, name: "lsl", imm: int64(shift), hasImm: true})
	}
	return true
}

// dumpPoolMac puts the literals of the section here, in the order of their
// loads and each aligned to its size. In a file of assembly they are a region
// of data among the instructions, as with .data_region.
func (a *assembler) dumpPoolMac() {
	if len(a.sec.sub.pools) == 0 {
		return
	}
	entries := a.sec.sub.pools[0].entries
	if len(entries) == 0 {
		return
	}
	a.sec.sub.pools = nil
	a.sec.sub.pooled = append(a.sec.sub.pooled, entries...)
	region := &asmRegion{from: a.loc(), kind: asmRegionKinds[""], pos: a.at}
	if a.mac.file {
		a.mac.regions = append(a.mac.regions, region)
	}
	a.mark('d')
	for _, e := range entries {
		a.align(uint64(e.size), 0, []byte{0})
		a.poolEntry(e, e.size)
	}
	region.to = a.loc()
}

// asmRegionKinds are the kinds of data that .data_region says: plain data,
// and tables of jumps with entries of 1, 2 and 4 bytes.
var asmRegionKinds = map[string]uint16{"": 1, "jt8": 2, "jt16": 3, "jt32": 4}

// directiveDataRegion is .data_region [jt8|jt16|jt32]: what follows, to
// .end_data_region, is data though it is among instructions. The object file
// lists the regions (LC_DATA_IN_CODE).
func (a *assembler) directiveDataRegion(s *asmScanner) *asmError {
	s.skip()
	at := s.pos
	kind, ok := asmRegionKinds[s.word()]
	switch {
	case !ok:
		return asmErrorf(at, "unknown region type in '.data_region' directive")
	case !a.mac.file:
		return asmErrorf(at, "the regions of data are listed for a file of assembly only, and this is the assembly of a C file")
	}
	if n := len(a.mac.regions); n > 0 && a.mac.regions[n-1].open() {
		return asmErrorf(at, "the .data_region before this one has no .end_data_region")
	}
	a.mac.regions = append(a.mac.regions, &asmRegion{from: a.loc(), kind: kind, pos: a.at})
	return s.end()
}

func (a *assembler) directiveEndDataRegion(s *asmScanner) *asmError {
	n := len(a.mac.regions)
	if n == 0 || !a.mac.regions[n-1].open() {
		return asmErrorf(0, ".end_data_region without a .data_region")
	}
	a.mac.regions[n-1].to = a.loc()
	return s.end()
}

// asmHintKinds are the groups of instructions that .loh names, with the
// number of each and the number of its instructions.
var asmHintKinds = map[string][2]uint64{
	"adrpadrp": {1, 2}, "adrpldr": {2, 2}, "adrpaddldr": {3, 3}, "adrpldrgotldr": {4, 3},
	"adrpaddstr": {5, 3}, "adrpldrgotstr": {6, 3}, "adrpadd": {7, 2}, "adrpldrgot": {8, 2},
}

// directiveLOH is .loh AdrpAdd L1, L2: the instructions at the labels take an
// address in a way that a linker may shorten once it knows the address. The
// object file lists the hints (LC_LINKER_OPTIMIZATION_HINT); a compiler
// writes them, and nothing depends on them.
func (a *assembler) directiveLOH(s *asmScanner) *asmError {
	s.skip()
	at := s.pos
	kind, ok := asmHintKinds[s.word()]
	if !ok {
		// The number in place of the name.
		s.pos = at
		n, err := s.constant()
		for _, k := range asmHintKinds {
			if err == nil && k[0] == uint64(n) {
				kind, ok = k, true
			}
		}
		if !ok {
			return asmErrorf(at, "invalid identifier in directive: .loh names AdrpAdrp, AdrpLdr, AdrpAddLdr, AdrpLdrGotLdr, "+
				"AdrpAddStr, AdrpLdrGotStr, AdrpAdd or AdrpLdrGot")
		}
	}
	if !a.mac.file {
		return asmErrorf(at, "the hints for a linker are listed for a file of assembly only, and this is the assembly of a C file")
	}
	hint := asmHint{kind: kind[0], pos: a.at}
	for i := uint64(0); i < kind[1]; i++ {
		if i > 0 && !s.accept(',') {
			return asmErrorf(s.pos, "expected comma: this .loh has %d labels", kind[1])
		}
		s.skip()
		name, err := s.symbolName()
		if err != nil {
			return err
		}
		hint.labels = append(hint.labels, a.symbol(name))
	}
	a.mac.hints = append(a.mac.hints, hint)
	return s.end()
}

// zerofill puts the symbol name into the section sec, which holds zeros and
// no bytes of the file, with size bytes aligned to 1<<log2. The text stays
// where it is.
func (a *assembler) zerofill(at int, sec *asmSection, name string, size, log2 int64) *asmError {
	was, sub, previous := a.sec, a.sec.sub, a.previous
	defer func() {
		a.sec, a.previous = was, previous
		a.sec.sub = sub
	}()
	a.enter(sec, 0)
	if name == "" {
		return nil
	}
	a.align(1<<log2, 0, nil)
	if err := a.label(at, name); err != nil {
		return err
	}
	a.fill(uint64(size), nil)
	return nil
}

// zerofillOperands reads the name, the size and the alignment of .zerofill,
// .tbss and .lcomm. The alignment is the power of 2.
func (a *assembler) zerofillOperands(s *asmScanner) (at int, name string, size, log2 int64, err *asmError) {
	s.skip()
	at = s.pos
	if name, err = s.symbolName(); err != nil {
		return
	}
	if !s.accept(',') {
		return at, "", 0, 0, s.unexpected()
	}
	where := s.pos
	if size, err = s.constant(); err != nil {
		return
	}
	if size < 0 || size > maxObjectSize {
		return at, "", 0, 0, asmErrorf(where, "size %d", size)
	}
	if s.accept(',') {
		where := s.pos
		if log2, err = s.constant(); err != nil {
			return
		}
		if log2 < 0 || 1<<min(log2, 62) > maxSectionAlign {
			return at, "", 0, 0, asmErrorf(where, "the alignment 2^%d", log2)
		}
	}
	return at, name, size, log2, s.end()
}

// directiveZerofill is .zerofill segment,section[,name,size[,alignment]].
func (a *assembler) directiveZerofill(s *asmScanner) *asmError {
	s.skip()
	at := s.pos
	var names [2]string
	for i := range names {
		start := s.pos
		for s.pos < len(s.src) && s.src[s.pos] != ',' && !isAsmBlank(s.src[s.pos]) {
			s.pos++
		}
		names[i] = s.src[start:s.pos]
		if i == 0 && !s.accept(',') {
			return s.unexpected()
		}
	}
	m, bad := machoSectionSpec(names[0] + "," + names[1])
	if bad != nil {
		return asmErrorf(at, "%s", bad)
	}
	sec := a.macSection(machoSectionKind{seg: m.seg, name: m.name, flags: machoSecZerofill})
	if !machoZeroType(sec.mac.flags) {
		return asmErrorf(at, ".zerofill is for a section of zeros, and %s holds bytes of the file: write .zero or .space there", sec.mac)
	}
	if !s.accept(',') {
		if err := s.end(); err != nil {
			return err
		}
		return a.zerofill(at, sec, "", 0, 0)
	}
	at, name, size, log2, err := a.zerofillOperands(s)
	if err != nil {
		return err
	}
	return a.zerofill(at, sec, name, size, log2)
}

// macZeros is a directive "name, size[, alignment]" that puts the symbol into
// that section of zeros, as .tbss and .lcomm.
func macZeros(seg, section string) asmDirective {
	return func(a *assembler, s *asmScanner) *asmError {
		at, name, size, log2, err := a.zerofillOperands(s)
		if err != nil {
			return err
		}
		return a.zerofill(at, a.macSection(machoStandard(seg, section)), name, size, log2)
	}
}

// directiveMacComm is .comm name, size[, alignment]: a tentative definition,
// which the linker gives a place. The alignment is the power of 2 here, where
// the directive for ELF has the number of bytes.
func (a *assembler) directiveMacComm(s *asmScanner) *asmError {
	at, name, size, log2, err := a.zerofillOperands(s)
	if err != nil {
		return err
	}
	sym := a.symbol(name)
	switch {
	case sym.kind != asmUndefined:
		return asmErrorf(at, "symbol '%s' is already defined", name)
	case log2 > 15:
		return asmErrorf(at, "the alignment 2^%d is more than a tentative definition can say", log2)
	}
	sym.kind, sym.common = asmCommon, [2]uint64{uint64(size), 1 << log2}
	return nil
}

// asmRelName is a relocation operator as the text writes it.
func asmRelName(rel string) string {
	if strings.HasPrefix(rel, "@") {
		return strings.ToUpper(rel)
	}
	return ":" + rel + ":"
}

// asmMacOperators are the operators of an address for macOS, as rel has them
// (asmreloc.go): the relocation that each makes on which kind of instruction.
var asmMacOperators = map[string]*asmRelocOp{
	"@page":        {adrp: asmRelocOperators["pg_hi21"].adrp},
	"@pageoff":     {add: asmRelocOperators["lo12"].add, ldst: asmRelocOperators["lo12"].ldst},
	"@gotpage":     {adrp: rAArch64AdrGotPage},
	"@gotpageoff":  {ldst: [5]uint32{rAArch64Ld64GotLo12NC, rAArch64Ld64GotLo12NC, rAArch64Ld64GotLo12NC, rAArch64Ld64GotLo12NC, rAArch64Ld64GotLo12NC}},
	"@tlvppage":    {adrp: rThreadVarPage21},
	"@tlvppageoff": {add: rThreadVarPageOff12, ldst: [5]uint32{rThreadVarPageOff12, rThreadVarPageOff12, rThreadVarPageOff12, rThreadVarPageOff12, rThreadVarPageOff12}},
}

// asmELFOperators says how the address that an operator of ELF takes is
// written for macOS.
var asmELFOperators = map[string]string{
	"lo12": "name@PAGEOFF", "pg_hi21": "name@PAGE", "pg_hi21_nc": "name@PAGE",
	"got": "name@GOTPAGE", "got_lo12": "name@GOTPAGEOFF",
	"tlsdesc": "name@TLVPPAGE", "tlsdesc_lo12": "name@TLVPPAGEOFF",
}

func (a *assembler) applyMac(f *asmFixup, code []byte, fix asmFix) *asmError {
	w, err := a.relocateMac(f, binary.LittleEndian.Uint32(code), fix)
	if err == nil {
		binary.LittleEndian.PutUint32(code, w)
	}
	return err
}
