package main

import (
	"cmp"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// asmfile.go — the assembler: text in, the sections, symbols and relocations of
// an object out. The first pass (run) places everything and encodes what has no
// symbols in it; the second (finish) does the rest, when every symbol is known.
// Statements are read by asmparse.go, directives are in asmdirective.go and
// macros in asmmacro.go. What as does was measured with GNU as 2.42.

type assembler struct {
	symbols  map[string]*asmSym
	order    []*asmSym
	numeric  map[int64]*asmNumeric
	aliases  map[string]string // of .req: register names
	macros   map[string]*asmMacro
	sections []*asmSection
	sec      *asmSection
	previous asmSectionAt // sec is nil if there is none
	pushed   [][2]asmSectionAt
	fixups   []*asmFixup
	groups   []*asmGroup
	cfi      asmCFI
	files    []string // of .file without a number

	sources []*asmSource
	at      asmPos // of the statement
	conds   []asmCond
	diags   []asmDiag
	expands int  // macro calls so far, the value of \@
	final   bool // every symbol is as defined as it will be
	ended   bool // .end

	unit       bool // the text of a C file (asmunit.go)
	statements int  // 1 in an asm statement of it

	directives map[string]asmDirective
	local      string    // what the name of a label begins with that only its file sees
	mac        *asmMac   // what the text has for macOS, nil for Linux (asmmacho.go)
	seq        int       // of the labels and instructions so far
	debug      *asmDebug // nil if no debug information is asked for (asmdebug.go)
}

type asmSectionAt struct {
	sec *asmSection
	sub int
}

// format is the dialect of the text: that of the target for the text of a
// program, and ELF's for the compiler's own (quadasm.go), whatever the target.
func newAssembler(format objectFormat) *assembler {
	a := &assembler{symbols: map[string]*asmSym{}, numeric: map[int64]*asmNumeric{}, aliases: map[string]string{}, macros: map[string]*asmMacro{},
		directives: asmDirectives, local: asmLocalPrefix(format)}
	for _, name := range []string{".text", ".data", ".bss"} {
		sec := a.newSection(name)
		sec.typ, sec.flags = asmSectionKind(name)
	}
	a.sec = a.sections[0]
	if format == formatMachO {
		a.forMacOS()
	}
	return a
}

// format is the dialect that the assembler reads.
func (a *assembler) format() objectFormat {
	if a.mac != nil {
		return formatMachO
	}
	return formatELF
}

// ── positions and messages ──────────────────────────────────────────────────

// asmPos is a place in the text.
type asmPos struct {
	src *asmSource
	off int
}

type asmDiag struct {
	pos     asmPos
	msg     string
	warning bool
}

func (a *assembler) report(pos asmPos, warning bool, format string, args ...any) {
	a.diags = append(a.diags, asmDiag{pos, fmt.Sprintf(format, args...), warning})
}

func (a *assembler) warn(format string, args ...any) { a.report(a.at, true, format, args...) }

func (a *assembler) failed() bool {
	return slices.ContainsFunc(a.diags, func(d asmDiag) bool { return !d.warning })
}

// asmDiagError is the messages of a text that does not assemble.
type asmDiagError string

func (e asmDiagError) Error() string { return string(e) }

// messages returns the messages, one to a line. Those of a macro have the place
// of the call.
func (a *assembler) messages() string {
	var out strings.Builder
	for _, d := range a.diags {
		kind := "error"
		if d.warning {
			if warnOpts.inhibit || asmOpts.noWarnings {
				continue
			}
			kind = "warning"
		}
		in := ""
		for d.pos.src != nil && d.pos.src.parent.src != nil {
			if in == "" && d.pos.src.what != "" {
				in = " (in " + d.pos.src.what + ")"
			}
			d.pos = d.pos.src.parent
		}
		file, line := d.pos.line()
		fmt.Fprintf(&out, "%s:%d: %s: %s%s\n", file, line, kind, d.msg, in)
	}
	return out.String()
}

// ── sections ────────────────────────────────────────────────────────────────

// asmFrag is a part of a section: bytes, then perhaps a tail whose size depends
// on symbols. The bytes of a section without contents are only counted.
type asmFrag struct {
	sec   *asmSection
	base  uint64
	known bool // base is settled
	order int  // among the fragments of the section, once they are laid out
	// placed is set of an asm statement in C code, whose base is its place in
	// that: enough for an alignment, not for the distance to another fragment.
	placed bool
	data   []byte
	size   uint64 // of the bytes
	tail   *asmTail
}

type asmTailKind int

const (
	asmTailAlign asmTailKind = iota
	asmTailOrg
	asmTailSkip
	asmTailULEB
	asmTailSLEB
)

type asmTail struct {
	kind  asmTailKind
	pos   asmPos
	expr  *asmExpr
	align uint64
	max   uint64 // of an alignment: it is left out if it takes more; 0 is no limit
	fill  []byte // the pattern, nil for that of the section
	size  uint64
	value int64
}

// asmLoc is a place in a section.
type asmLoc struct {
	frag *asmFrag
	off  uint64
}

// fixed reports whether what the bytes are aligned to is known.
func (f *asmFrag) fixed() bool { return f.known || f.placed }

func (l asmLoc) address() uint64 { return l.frag.base + l.off }

type asmSub struct {
	n      int
	frags  []*asmFrag
	pools  [3][]asmPoolEntry // of 4, 8 and 16 bytes
	pooled []asmPoolEntry    // for macOS: the entries that the pools before here have
}

type asmSection struct {
	name    string
	typ     elf.SectionType
	flags   elf.SectionFlag
	entsize uint64
	align   uint64
	group   *asmGroup
	linked  string // the symbol or section that this one is ordered by
	unique  int64  // of ",unique,N", or -1

	subs  []*asmSub
	sub   *asmSub // the current one
	state byte    // what is being put in: 'x' instructions, 'd' data
	marks []asmMark
	code  bool // it has instructions
	out   *relSection
	size  uint64

	// For macOS (asmmacho.go).
	mac   *machoSectionKind
	began bool      // the text has been in it
	cuts  int       // for macOS: the alignments and .org so far, where LLVM begins a fragment of its own
	atoms []*asmSym // all of them, in the order of their places
}

type asmGroup struct {
	name   string
	comdat bool
}

// asmMark is a mapping symbol.
type asmMark struct {
	loc  asmLoc
	kind byte
}

func (s *asmSection) subsection(n int) *asmSub {
	i, found := slices.BinarySearchFunc(s.subs, n, func(sub *asmSub, n int) int { return cmp.Compare(sub.n, n) })
	if !found {
		s.subs = slices.Insert(s.subs, i, &asmSub{n: n, frags: []*asmFrag{{sec: s, known: n == 0}}})
	}
	return s.subs[i]
}

func (a *assembler) newSection(name string) *asmSection {
	s := &asmSection{name: name, align: 1, unique: -1}
	s.sub = s.subsection(0)
	a.sections = append(a.sections, s)
	return s
}

// enter makes sec the current section.
func (a *assembler) enter(sec *asmSection, sub int) {
	a.previous, a.sec = asmSectionAt{a.sec, a.sec.sub.n}, sec
	sec.sub = sec.subsection(sub)
	sec.state = 0 // it may be another subsection
	if a.mac != nil && !sec.began {
		a.begin(sec)
	}
}

func (s *asmSection) frag() *asmFrag { return s.sub.frags[len(s.sub.frags)-1] }

// loc is the current place.
func (a *assembler) loc() asmLoc { f := a.sec.frag(); return asmLoc{f, f.size} }

// mark says what the next bytes are.
func (a *assembler) mark(kind byte) {
	if s := a.sec; s.state != kind {
		s.state = kind
		s.marks = append(s.marks, asmMark{a.loc(), kind})
	}
}

// emit puts data into the current section.
func (a *assembler) emit(data []byte) {
	f := a.sec.frag()
	f.size += uint64(len(data))
	if a.sec.typ == elf.SHT_NOBITS {
		if slices.ContainsFunc(data, func(b byte) bool { return b != 0 }) {
			a.report(a.at, false, "attempt to store non-zero value in section '%s'", a.sec.name)
		}
		return
	}
	f.data = append(f.data, data...)
}

// fill puts n bytes into the current section, a repeated pattern, zeros if it is nil.
func (a *assembler) fill(n uint64, pattern []byte) {
	if n > maxObjectSize {
		a.report(a.at, false, "%d bytes are too many", n)
		return
	}
	if a.sec.typ == elf.SHT_NOBITS {
		a.sec.frag().size += n
		return
	}
	a.emit(repeatPattern(int(n), pattern))
}

func repeatPattern(n int, pattern []byte) []byte {
	out := make([]byte, n)
	if len(pattern) > 0 {
		for i := range out {
			out[i] = pattern[i%len(pattern)]
		}
	}
	return out
}

// addTail ends the fragment with something whose size is not known, unless it is.
func (a *assembler) addTail(t *asmTail) {
	f := a.sec.frag()
	t.pos = a.at
	if t.kind == asmTailOrg {
		a.sec.cuts++
	}
	if a.mac != nil && t.kind == asmTailSkip && t.expr.op != "" {
		// LLVM takes the size of .space and .fill as it takes the value that
		// a symbol is set to: the distance of two labels of a section is a
		// number there wherever they are (set).
		t.expr = &asmExpr{op: "s", sym: &asmSym{asm: a, kind: asmExprSym, expr: t.expr, anon: true, called: t.expr.String()}}
	}
	if known, _ := t.measure(f); known && f.fixed() {
		if t.size > maxObjectSize {
			a.report(a.at, false, "%d bytes are too many", t.size)
			return
		}
		if a.sec.typ == elf.SHT_NOBITS {
			f.size += t.size
			return
		}
		a.emit(t.bytes(f))
		return
	}
	f.tail = t
	a.sec.sub.frags = append(a.sec.sub.frags, &asmFrag{sec: a.sec})
}

// measure finds the size of the tail of f with what is known now.
func (t *asmTail) measure(f *asmFrag) (bool, *asmError) {
	end := f.base + f.size
	if t.expr != nil && t.kind != asmTailOrg {
		v, state := t.expr.eval()
		switch {
		case state == asmEvalError:
			return false, asmErrorf(0, "%s", t.expr.problem())
		case state != asmEvalDone || !v.isNumber():
			return false, asmErrorf(0, "the value of '%s' is not a constant", t.expr)
		}
		t.value = v.n
	}
	switch t.kind {
	case asmTailAlign:
		t.size = alignUp64(end, t.align) - end
		if t.max != 0 && t.size > t.max {
			t.size = 0
		}
	case asmTailOrg:
		v, state := t.expr.eval()
		if state != asmEvalDone || v.sub != nil {
			return false, asmErrorf(0, "the value of '%s' is not a place in this section", t.expr)
		}
		to := uint64(v.n)
		if v.add != nil {
			loc, n, ok := v.add.place()
			if !ok || loc.frag.sec != f.sec {
				return false, asmErrorf(0, "the value of '%s' is not a place in this section", t.expr)
			}
			if !loc.frag.known && loc.frag != f {
				return false, nil
			}
			to += loc.address() + uint64(n)
		}
		if f.fixed() && to < end {
			return false, asmErrorf(0, "attempt to move .org backwards")
		}
		t.size = to - end
	case asmTailSkip:
		if t.value < 0 {
			return false, asmErrorf(0, "%d bytes to skip", t.value)
		}
		t.size = uint64(t.value)
	default:
		t.size = max(t.size, uint64(len(asmLEB(t.value, t.kind == asmTailSLEB, 0)))) // never shorter again
	}
	return true, nil
}

// bytes is the contents of the tail of f.
func (t *asmTail) bytes(f *asmFrag) []byte {
	switch t.kind {
	case asmTailULEB, asmTailSLEB:
		return asmLEB(t.value, t.kind == asmTailSLEB, int(t.size))
	case asmTailAlign:
		if t.fill == nil && f.sec.flags&elf.SHF_EXECINSTR != 0 {
			return asmNops(f.base+f.size, int(t.size))
		}
	}
	return repeatPattern(int(t.size), t.fill)
}

// asmNops is n bytes from an address on: zeros up to a multiple of 4, then NOPs.
func asmNops(from uint64, n int) []byte {
	out := make([]byte, n)
	for i := int(-from & 3); i+4 <= n; i += 4 {
		binary.LittleEndian.PutUint32(out[i:], encNOP())
	}
	return out
}

// asmLEB is v in LEB128, in at least size bytes.
func asmLEB(v int64, signed bool, size int) []byte {
	var out []byte
	for u := uint64(v); ; {
		b := byte(u & 0x7F)
		if signed {
			u = uint64(int64(u) >> 7)
		} else {
			u >>= 7
		}
		done := u == 0 && (!signed || b&0x40 == 0) || signed && int64(u) == -1 && b&0x40 != 0
		if done && len(out)+1 >= size {
			return append(out, b)
		}
		out = append(out, b|0x80)
	}
}

// align aligns the current place to n bytes, a power of 2.
func (a *assembler) align(n, limit uint64, fill []byte) {
	s := a.sec
	s.align = max(s.align, n)
	s.cuts++
	if n <= 1 {
		return
	}
	if fill == nil && s.flags&elf.SHF_EXECINSTR != 0 {
		loc := a.loc()
		if known := loc.frag.fixed(); known && loc.address()%4 == 0 || !known && s.state == 'x' {
			a.markIfGrows(n, limit)
		} else if known && loc.address()%n != 0 && (limit == 0 || alignUp64(loc.address(), n)-loc.address() <= limit) {
			// Zeros, then NOPs.
			a.mark('d')
			pad := min(-loc.address()&3, alignUp64(loc.address(), n)-loc.address())
			a.fill(pad, nil)
			if a.loc().address()%n != 0 {
				a.mark('x')
			}
		}
	}
	a.addTail(&asmTail{kind: asmTailAlign, align: n, max: limit, fill: fill})
}

// markIfGrows marks NOPs, if an alignment puts any.
func (a *assembler) markIfGrows(n, limit uint64) {
	loc := a.loc()
	if loc.frag.fixed() {
		pad := alignUp64(loc.address(), n) - loc.address()
		if pad == 0 || limit != 0 && pad > limit {
			return
		}
	}
	a.mark('x')
}

// ── symbols ─────────────────────────────────────────────────────────────────

type asmSymKind int

const (
	asmUndefined asmSymKind = iota
	asmLabelSym
	asmExprSym
	asmCommon
)

type asmSym struct {
	asm    *assembler
	name   string
	kind   asmSymKind
	loc    asmLoc
	pos    asmPos // of the label
	expr   *asmExpr
	busy   bool // its expression is being evaluated
	anon   bool // a place, or a numeric label: it has no name in the object
	begins bool // it is the name of a section, and where that begins (nameSections)
	called string

	bind    elf.SymBind
	bound   bool // a directive gave the binding
	typ     elf.SymType
	other   byte
	size    *asmExpr
	keep    bool      // it is in the object whatever its name
	common  [2]uint64 // size and alignment
	weakref *asmSym   // of .weakref: what the name stands for
	weakUse bool      // is used through a .weakref only
	strong  bool      // is used by its own name
	sec     *asmSection
	out     *relSym

	// For macOS (asmmacho.go).
	seq       int    // of its label among the labels and instructions
	cut       int    // for macOS: the cuts of its section when it got its place
	desc      uint16 // what a directive says of it in n_desc
	directive bool   // a directive set it, and not '='
	listed    bool   // a directive names it: it is in the table of symbols with or without a reference
	inReloc   bool   // a relocation names it though its name is a local one
	cfiOnly   bool   // only .cfi_personality or .cfi_lsda has named it so far
	fromC     string // of a symbol of the C code: its name for the object writer
}

func (s *asmSym) String() string {
	if s.called != "" {
		return s.called
	}
	return s.name
}

// symbol returns the symbol of a name, which begins to exist with its first use.
func (a *assembler) symbol(name string) *asmSym {
	s := a.symbols[name]
	if s == nil {
		s = &asmSym{asm: a, name: name}
		a.symbols[name] = s
		a.order = append(a.order, s)
	} else if s.cfiOnly && !a.cfi.naming {
		// Its place among the symbols is where it is named now.
		s.cfiOnly = false
		a.order = append(slices.DeleteFunc(a.order, func(t *asmSym) bool { return t == s }), s)
	}
	return s
}

// here returns a symbol for the current place.
func (a *assembler) here() *asmSym {
	return a.placed(&asmSym{asm: a, called: ".", kind: asmLabelSym, loc: a.loc(), anon: true})
}

// placed is the symbol s, which has just got its place. For macOS a label has
// its number among the labels and instructions (asmmacho.go).
func (a *assembler) placed(s *asmSym) *asmSym {
	if a.mac != nil {
		a.seq++
		s.seq, s.cut = a.seq, s.loc.frag.sec.cuts
	}
	return s
}

// asmNumeric are the last and the next of the labels with one number.
type asmNumeric struct{ last, next *asmSym }

func (a *assembler) numericLabels(n int64) *asmNumeric {
	l := a.numeric[n]
	if l == nil {
		l = &asmNumeric{next: &asmSym{asm: a, called: fmt.Sprintf("%df", n), anon: true}}
		a.numeric[n] = l
	}
	return l
}

// numericLabel is the label that "1b" or "1f" names.
func (a *assembler) numericLabel(at int, word string) (*asmSym, *asmError) {
	n, err := strconv.ParseInt(word[:len(word)-1], 10, 64)
	if err != nil {
		return nil, asmErrorf(at, "'%s' is not a number", word)
	}
	l := a.numericLabels(n)
	if word[len(word)-1] == 'f' {
		return l.next, nil
	}
	if l.last == nil {
		return nil, asmErrorf(at, "there is no label '%d' before this", n)
	}
	return l.last, nil
}

// label defines a label at the current place.
func (a *assembler) label(at int, name string) *asmError {
	if name[0] >= '0' && name[0] <= '9' {
		n, err := strconv.ParseInt(name, 10, 64)
		if err != nil {
			return asmErrorf(at, "'%s' is not a label", name)
		}
		l := a.numericLabels(n)
		l.last = l.next
		l.last.kind, l.last.loc = asmLabelSym, a.loc()
		a.placed(l.last)
		l.next = &asmSym{asm: a, called: l.last.called, anon: true}
		return nil
	}
	if name == "." {
		return asmErrorf(at, "'.' is not a label")
	}
	s := a.symbol(name)
	switch {
	case s.kind == asmExprSym && s.expr.op == "":
		s = a.renew(s)
	case s.kind == asmLabelSym && s.loc == a.loc():
		return nil
	case s.kind != asmUndefined || s.weakref != nil:
		return asmErrorf(at, "symbol '%s' is already defined", name)
	}
	s.kind, s.loc, s.pos = asmLabelSym, a.loc(), a.at
	a.placed(s)
	return nil
}

// renew makes another symbol of the name of s, which keeps what was said of the
// name. Expressions that were read before still mean the old one.
func (a *assembler) renew(s *asmSym) *asmSym {
	t := *s
	t.kind, t.expr, t.out = asmUndefined, nil, nil
	a.symbols[s.name] = &t
	a.order[slices.Index(a.order, s)] = &t
	return &t
}

// set gives a symbol the value of an expression.
func (a *assembler) set(at int, name string, e *asmExpr, once bool) *asmError {
	s := a.symbol(name)
	if s.kind != asmUndefined && (once || s.kind != asmExprSym) || s.weakref != nil {
		return asmErrorf(at, "symbol '%s' is already defined", name)
	}
	if s.kind == asmExprSym {
		s = a.renew(s)
	}
	s.kind, s.expr = asmExprSym, e
	return nil
}

// value is the value of the symbol in an expression.
func (s *asmSym) value() (asmValue, asmEvalState) {
	if s.kind == asmExprSym {
		if s.busy {
			return asmValue{}, asmEvalError
		}
		s.busy = true
		v, state := s.set()
		s.busy = false
		if state != asmEvalDone || v.isNumber() || v.sub != nil {
			return v, state
		}
	}
	return asmValue{add: s}, asmEvalDone
}

// base follows what the symbol is set to: to another symbol, and a distance.
func (s *asmSym) base() (*asmSym, int64) {
	n := int64(0)
	for i := 0; s.kind == asmExprSym && i < 100; i++ {
		v, state := s.set()
		if state != asmEvalDone || v.add == nil || v.sub != nil {
			break
		}
		s, n = v.add, n+v.n
	}
	return s, n
}

// set is the value of what the symbol is set to. For macOS the distance of two
// labels is a number there wherever they are, and elsewhere only where no
// label that a linker sees is between them (sameAtom).
func (s *asmSym) set() (asmValue, asmEvalState) {
	if m := s.asm.mac; m != nil {
		m.inSet++
		defer func() { m.inSet-- }()
	}
	return s.expr.eval()
}

// place returns where the symbol is, ok if it is in this file, and a distance.
func (s *asmSym) place() (asmLoc, int64, bool) {
	b, n := s.base()
	return b.loc, n, b.kind == asmLabelSym
}

func (s *asmSym) settled() bool { return s.asm.final }

// distance returns s - t. same says that they are in one section, or one
// symbol, but not that the distance is known already.
func (s *asmSym) distance(t *asmSym) (d int64, known, same bool) {
	a, n := s.base()
	b, m := t.base()
	if mac := s.asm.mac; mac != nil && mac.inSet == 0 && (a != s || b != t) {
		// A symbol that is set to a label is a place of its own for LLVM
		// wherever its value is not asked for in setting another: it is in a
		// relocation by its name, and at no distance that is a number.
		switch {
		case a != s && a.kind == asmLabelSym, b != t && b.kind == asmLabelSym:
			return 0, false, false
		case !s.asm.final && (a.kind == asmUndefined || b.kind == asmUndefined):
			return 0, false, true // which may be a label yet
		}
	}
	if a == b {
		return n - m, true, true
	}
	if a.kind != asmLabelSym || b.kind != asmLabelSym {
		return 0, false, !s.asm.final && (a.kind == asmUndefined || b.kind == asmUndefined)
	}
	if m := s.asm.mac; m != nil && m.apart {
		return 0, false, false
	}
	if m := s.asm.mac; m != nil && m.inSet == 0 && a.loc.frag.sec == b.loc.frag.sec {
		// LLVM takes the distance where it is asked for if nothing but bytes
		// is between the two, and at the end only if no linker moves one of
		// them (asmmacho.go).
		if !s.asm.final && (a.loc.frag != b.loc.frag || a.cut != b.cut) {
			return 0, false, true
		}
		if s.asm.final && !a.sameAtom(b) {
			return 0, false, false
		}
	}
	switch {
	case a.loc.frag == b.loc.frag:
		return int64(a.loc.off-b.loc.off) + n - m, true, true
	case a.loc.frag.sec != b.loc.frag.sec:
		return 0, false, false
	case a.loc.frag.known && b.loc.frag.known:
		return int64(a.loc.address()-b.loc.address()) + n - m, true, true
	}
	return 0, false, true
}

// isLocalName reports whether the name is of a label that only its file sees:
// one that begins as the dialect of its assembler has it (asmLocalPrefix).
func (s *asmSym) isLocalName() bool {
	local := asmLocalPrefix(formatELF)
	if s.asm != nil {
		local = s.asm.local
	}
	return s.anon || strings.HasPrefix(s.name, local)
}

// ── fixups ──────────────────────────────────────────────────────────────────

// asmFixup is something put into a section that is completed at the end.
type asmFixup struct {
	loc   asmLoc
	pos   asmPos
	inst  *asmInst // an instruction, or
	expr  *asmExpr // the value of
	size  int      // bytes, or
	rtype uint32   // a relocation of this type on what follows, or
	link  *asmLink // one of the C code
	seq   int      // for macOS: of an instruction among the labels and instructions
	got   bool     // for macOS: the value is the address of the symbol's entry in the table of addresses (@GOT)
}

// alignCode makes the current place one for an instruction, and the section
// one of instructions. A file of assembly for macOS is the exception: LLVM
// aligns there only what an alignment directive aligns, and an instruction
// after one byte of data is at an odd address. known says that the address
// of the place is.
func (a *assembler) alignCode(known bool) {
	if a.mac != nil && a.mac.file {
		return
	}
	if a.sec.state == 'd' && (!known || a.loc().address()%4 != 0) {
		a.align(4, 0, []byte{0})
	}
	a.sec.align = max(a.sec.align, 4)
}

// instruction places an instruction.
func (a *assembler) instruction(inst asmInst) *asmError {
	if err := a.beforeInstruction(inst); err != nil {
		return err
	}
	word, pending := uint32(0), inst.pending()
	if !pending {
		var fix *asmReloc
		var err *asmError
		if word, fix, err = encodeAsm(inst); err != nil {
			return err
		}
		pending = fix != nil
	} else if asmTable()[inst.name] == nil {
		return asmErrorf(inst.pos, "unknown instruction '%s'", inst.name)
	}
	a.putInstruction(inst, word, pending)
	return nil
}

// beforeInstruction makes the place ready for an instruction.
func (a *assembler) beforeInstruction(inst asmInst) *asmError {
	// Data before it may have left the place unaligned.
	a.alignCode(a.loc().frag.fixed())
	a.mark('x')
	a.sec.code = true
	if a.sec.typ == elf.SHT_NOBITS {
		return asmErrorf(inst.pos, "an instruction in section '%s'", a.sec.name)
	}
	return nil
}

// putInstruction puts the word of an instruction here. pending says that the
// word is completed at the end, when its labels have their places.
func (a *assembler) putInstruction(inst asmInst, word uint32, pending bool) {
	if pending {
		a.seq++
		a.fixups = append(a.fixups, &asmFixup{loc: a.loc(), pos: a.at, inst: &inst, seq: a.seq})
	}
	a.noteLine()
	a.emit(binary.LittleEndian.AppendUint32(nil, word))
}

// data puts the value of an expression into size bytes.
func (a *assembler) data(at int, e *asmExpr, size int) {
	a.mark('d')
	v, state := e.eval()
	if state == asmEvalDone && v.isNumber() {
		a.emit(a.integer(v.n, size))
		return
	}
	a.fixups = append(a.fixups, &asmFixup{loc: a.loc(), pos: asmPos{a.at.src, a.at.off + at}, expr: e, size: size})
	a.emit(make([]byte, size))
}

// integer is n in size bytes, with a warning if it does not fit.
func (a *assembler) integer(n int64, size int) []byte {
	if bits := 8 * size; bits < 64 && (n >= 1<<bits || n < -1<<bits) {
		a.warn("value %#x truncated to %#x", uint64(n), uint64(n)&(1<<bits-1))
	}
	return binary.LittleEndian.AppendUint64(nil, uint64(n))[:size]
}

// ── the end of the text ─────────────────────────────────────────────────────

// finish completes the sections.
func (a *assembler) finish() {
	if len(a.conds) > 0 {
		a.report(a.conds[len(a.conds)-1].pos, false, "this .if has no .endif")
	}
	for _, sec := range a.sections {
		for _, sub := range sec.subs {
			a.sec, sec.sub = sec, sub
			a.dumpPools()
		}
	}
	a.nameSections()
	a.final = true
	a.layout()
	a.finishCFI()
	a.nameSections() // it may have made one
	a.layout()
	for _, l := range a.numeric {
		l.next.kind = asmUndefined
	}
	if a.failed() {
		return
	}
	for _, sec := range a.sections {
		sec.out = &relSection{name: sec.name, typ: sec.typ, flags: sec.flags, align: sec.align, entsize: sec.entsize, size: sec.size}
		if sec.group != nil {
			sec.out.flags |= elf.SHF_GROUP
		}
		if sec.typ == elf.SHT_NOBITS {
			continue
		}
		for _, sub := range sec.subs {
			for _, f := range sub.frags {
				sec.out.data = append(sec.out.data, f.data...)
				if f.tail != nil {
					sec.out.data = append(sec.out.data, f.tail.bytes(f)...)
				}
			}
		}
	}
	for _, sec := range a.sections {
		if sec.linked == "" {
			continue
		}
		sec.out.flags |= elf.SHF_LINK_ORDER
		if s := a.symbols[sec.linked]; s != nil && s.kind == asmLabelSym {
			sec.out.linked = s.loc.frag.sec.out
		} else if i := slices.IndexFunc(a.sections, func(t *asmSection) bool { return t.name == sec.linked }); i >= 0 {
			sec.out.linked = a.sections[i].out
		} else if sec.linked != "0" {
			a.report(asmPos{}, false, "section '%s' is ordered by '%s', which is not here", sec.name, sec.linked)
		}
	}
	if a.mac != nil {
		a.settle()
		a.finishMac()
	}
	for _, f := range a.fixups {
		a.at = f.pos
		if err := a.complete(f); err != nil {
			a.report(asmPos{f.pos.src, f.pos.off + err.pos}, false, "%s", err.msg)
		}
	}
	for _, sec := range a.sections {
		slices.SortStableFunc(sec.out.relas, func(x, y relRela) int { return cmp.Compare(x.offset, y.offset) })
	}
}

// nameSections makes the name of a section, if the text uses it and nothing
// says what it is, a label where the section begins. On macOS no symbol has
// such a name. What .globl, .weak or .local names is a symbol, and stays one.
func (a *assembler) nameSections() {
	if a.mac != nil {
		return
	}
	for _, sec := range a.sections {
		if s := a.symbols[sec.name]; s != nil && s.kind == asmUndefined && !s.bound && s.weakref == nil {
			s.kind, s.loc, s.anon, s.begins = asmLabelSym, asmLoc{frag: sec.subs[0].frags[0]}, true, true
		}
	}
}

// orderFrags numbers the fragments of each section in the order of their
// places.
func (a *assembler) orderFrags() {
	for _, sec := range a.sections {
		n := 0
		for _, sub := range sec.subs {
			for _, f := range sub.frags {
				f.order = n
				n++
			}
		}
	}
}

// layout settles the addresses. The sizes depend on addresses and these on the
// sizes before them, so it goes on until nothing changes.
func (a *assembler) layout() {
	for _, sec := range a.sections {
		for _, sub := range sec.subs {
			for _, f := range sub.frags {
				f.known = true
			}
		}
	}
	for round := 0; ; round++ {
		changed := false
		var bad []asmDiag
		for _, sec := range a.sections {
			at := uint64(0)
			for _, sub := range sec.subs {
				for _, f := range sub.frags {
					if f.base != at {
						f.base, changed = at, true
					}
					at += f.size
					if f.tail == nil {
						continue
					}
					before := f.tail.size
					if _, err := f.tail.measure(f); err != nil {
						bad = append(bad, asmDiag{pos: f.tail.pos, msg: err.msg})
						f.tail.size = 0
					}
					if f.tail.size > maxObjectSize {
						bad = append(bad, asmDiag{pos: f.tail.pos, msg: fmt.Sprintf("%d bytes are too many", f.tail.size)})
						f.tail.size = 0
					}
					changed = changed || f.tail.size != before
					at += f.tail.size
				}
			}
			sec.size = at
		}
		if !changed || round > 200 {
			a.diags = append(a.diags, bad...)
			if changed {
				a.report(asmPos{}, false, "the sizes of the sections do not settle")
			}
			return
		}
	}
}

// complete does what a fixup asks for.
func (a *assembler) complete(f *asmFixup) *asmError {
	sec := f.loc.frag.sec
	at := f.loc.address()
	if l := f.link; l != nil {
		r := relRela{offset: at, typ: l.typ, addend: l.addend}
		if l.sym != nil {
			l.sym.strong = true
			r.sym = l.sym.object()
		} else {
			r.section, r.addend = l.to.frag.sec.out, int64(l.to.address())
		}
		sec.out.relas = append(sec.out.relas, r)
		return nil
	}
	if f.inst != nil {
		if err := f.inst.resolve(); err != nil {
			return err
		}
		word, fix, err := encodeAsm(*f.inst)
		if err != nil {
			return err
		}
		if fix != nil {
			if a.mac != nil {
				word, err = a.relocateMac(f, word, fix)
			} else {
				word, err = a.relocate(sec, at, word, fix)
			}
			if err != nil {
				err.pos += f.inst.pos
				return err
			}
		}
		binary.LittleEndian.PutUint32(sec.out.data[at:], word)
		return nil
	}
	if a.mac != nil {
		return a.completeMac(f)
	}
	v, state := f.expr.eval()
	if state != asmEvalDone {
		return asmErrorf(0, "%s", f.expr.problem())
	}
	if f.rtype != 0 {
		_, err := a.relocate(sec, at, 0, &asmReloc{typ: f.rtype, val: v})
		return err
	}
	if v.isNumber() {
		copy(sec.out.data[at:], a.integer(v.n, f.size))
		return nil
	}
	types := map[int]uint32{2: elfR(elf.R_AARCH64_ABS16), 4: elfR(elf.R_AARCH64_ABS32), 8: elfR(elf.R_AARCH64_ABS64)}
	if v.sub != nil {
		loc, n, ok := v.sub.place()
		if !ok || loc.frag.sec != sec || v.add == nil {
			return asmErrorf(0, "the value of '%s' cannot be a relocation", f.expr)
		}
		types = map[int]uint32{2: elfR(elf.R_AARCH64_PREL16), 4: elfR(elf.R_AARCH64_PREL32), 8: elfR(elf.R_AARCH64_PREL64)}
		v = asmValue{add: v.add, n: v.n + int64(at-loc.address()) - n}
	}
	if types[f.size] == 0 {
		return asmErrorf(0, "there is no relocation for the value of '%s' in %d bytes", f.expr, f.size)
	}
	_, err := a.relocate(sec, at, 0, &asmReloc{typ: types[f.size], val: v})
	return err
}

func elfR(r elf.R_AARCH64) uint32 { return uint32(r) }

// asmReloc is the relocation that an operand asks for.
type asmReloc struct {
	typ uint32
	val asmValue
	rel string // the operator that asked, "" if none did
}

// withoutSymbol does what a relocation comes to for both systems when its
// value is of no one symbol: a difference of two is an error, and a number
// where a distance is expected is the distance, not an address, as with as.
// done is false if the relocation is still to be made.
func (r *asmReloc) withoutSymbol(word uint32) (out uint32, done bool, err *asmError) {
	switch {
	case r.val.sub != nil:
		return word, true, asmErrorf(0, "the difference of two symbols cannot be a relocation")
	case r.val.add != nil || !asmPCRelative(r.typ):
		return word, false, nil
	}
	word, bad := relocInsn(word, r.typ, 0, uint64(r.val.n))
	if bad != nil {
		return word, true, asmErrorf(0, "%s", bad)
	}
	return word, true, nil
}

// relocate applies a relocation to the instruction word at the address at, if
// the distance is known here, or puts it into the object.
func (a *assembler) relocate(sec *asmSection, at uint64, word uint32, r *asmReloc) (uint32, *asmError) {
	if word, done, err := r.withoutSymbol(word); done {
		return word, err
	}
	relative := asmPCRelative(r.typ)
	if r.val.add == nil {
		sec.out.relas = append(sec.out.relas, relRela{offset: at, typ: r.typ, addend: r.val.n})
		return word, nil
	}
	s, n := r.val.add, r.val.n
	if asmTLSReloc(r.typ) && r.typ != elfR(elf.R_AARCH64_TLSDESC_CALL) {
		if b, _ := s.base(); b.typ == elf.STT_NOTYPE {
			b.typ = elf.STT_TLS
		}
	}
	local := s.binding() == elf.STB_LOCAL
	if b, _ := s.base(); local || s.weakref != nil || b.kind == asmUndefined {
		b, d := s.base()
		s, n = b, n+d
	}
	if s.weakref != nil {
		s = s.weakref
	} else {
		s.strong = true
	}
	if s.kind == asmLabelSym && local {
		to := s.loc.frag.sec
		if relative && to == sec && s.typ != elf.STT_GNU_IFUNC {
			word, err := relocInsn(word, r.typ, at, s.loc.address()+uint64(n))
			if err != nil {
				return word, asmErrorf(0, "%s", err)
			}
			return word, nil
		}
		if to.flags&elf.SHF_TLS == 0 && !asmTLSReloc(r.typ) && (to.flags&elf.SHF_MERGE == 0 || n == 0 || s.begins) && s.typ != elf.STT_GNU_IFUNC {
			sec.out.relas = append(sec.out.relas, relRela{offset: at, typ: r.typ, section: to.out, addend: n + int64(s.loc.address())})
			return word, nil
		}
	}
	if s.kind == asmUndefined && s.anon {
		return word, asmErrorf(0, "there is no label '%s' after this", strings.TrimSuffix(s.called, "f"))
	}
	sec.out.relas = append(sec.out.relas, relRela{offset: at, typ: r.typ, sym: s.object(), addend: n})
	return word, nil
}

// asmPCRelative reports whether the assembler can apply a relocation to a place
// in the same section: the field is a distance that no page is counted in.
func asmPCRelative(typ uint32) bool {
	switch typ {
	case rAArch64Call26, rAArch64Jump26, rAArch64CondBr19, rAArch64TstBr14, rAArch64LdPrelLo19, rAArch64AdrPrelLo21:
		return true
	}
	return false
}

func asmTLSReloc(typ uint32) bool { return typ >= 512 && typ <= 573 }

// ── the object ──────────────────────────────────────────────────────────────

// binding is the binding of the symbol in the object.
func (s *asmSym) binding() elf.SymBind {
	switch {
	case s.anon:
		return elf.STB_LOCAL
	case s.weakUse && !s.strong && !s.bound:
		return elf.STB_WEAK
	case s.bound:
		return s.bind
	case s.kind == asmUndefined, s.kind == asmCommon:
		return elf.STB_GLOBAL
	}
	return elf.STB_LOCAL
}

// object returns the symbol of the object.
func (s *asmSym) object() *relSym {
	if s.out == nil {
		s.out = &relSym{name: s.objectName()}
	}
	return s.out
}

// objectName is the name of the symbol for the object writer: for macOS the
// one that it writes as the name in the text (macho.go). A symbol of the C
// code keeps the name that the object writer gave it, by which it knows its
// own, as the end of the string literals.
func (s *asmSym) objectName() string {
	if s.fromC != "" {
		return s.fromC
	}
	if s.asm != nil && s.asm.mac != nil {
		return nameOfSymbol(s.name)
	}
	return s.name
}

// addTo hands the sections and symbols to l, which writes an object.
func (a *assembler) addTo(l *relLinker) {
	groups := map[string]*relGroup{}
	for _, sec := range a.sections {
		l.sections = append(l.sections, sec.out)
		if sec.group != nil {
			g := groups[sec.group.name]
			if g == nil {
				g = &relGroup{name: sec.group.name, comdat: sec.group.comdat}
				groups[g.name] = g
				l.groups = append(l.groups, g)
			}
			g.members = append(g.members, sec.out)
		}
		if !sec.code && sec.flags&elf.SHF_EXECINSTR == 0 || a.mac != nil {
			continue // an object file of macOS does not mark data in code so
		}
		if a.unit {
			// The C code came last, but the statements are in it.
			slices.SortStableFunc(sec.marks, func(x, y asmMark) int { return cmp.Compare(x.loc.address(), y.loc.address()) })
			sec.marks = slices.CompactFunc(sec.marks, func(x, y asmMark) bool { return x.kind == y.kind })
		}
		for i, m := range sec.marks {
			if i+1 < len(sec.marks) && sec.marks[i+1].loc.address() == m.loc.address() && sec.marks[i+1].loc.frag != m.loc.frag {
				continue
			}
			l.locals = append(l.locals, &relSym{name: "$" + string(m.kind), section: sec.out, value: m.loc.address()})
		}
	}
	for _, f := range a.files {
		if a.mac == nil {
			l.locals = append(l.locals, &relSym{name: f, typ: elf.STT_FILE, special: elf.SHN_ABS})
		}
	}
	for _, s := range a.order {
		b, n := s.base()
		switch {
		case s.weakref != nil:
			continue
		case s.out != nil:
		case s.isLocalName() && !s.keep:
			continue
		case b.kind == asmUndefined && s != b && a.mac != nil && s.listed:
			a.report(s.pos, false, "'%s' is set to '%s', which this file does not define: "+
				"an object file of macOS says that with an indirect symbol, which gaston does not write", s.name, b.name)
			continue
		case b.kind == asmUndefined && !(s == b && (s.bound && s.bind != elf.STB_WEAK || s.typ != 0 || s.other != 0 || s.size != nil || s.listed)):
			continue // only mentioned
		}
		o := s.object()
		o.bind, o.typ, o.other = s.binding(), s.typ, s.other
		switch b.kind {
		case asmLabelSym:
			o.section, o.value = b.loc.frag.sec.out, b.loc.address()+uint64(n)
			if o.typ == elf.STT_NOTYPE {
				o.typ = b.typ
			}
			if b.loc.frag.sec.flags&elf.SHF_TLS != 0 {
				o.typ = elf.STT_TLS
			}
		case asmExprSym:
			v, state := b.set()
			if state != asmEvalDone || !v.isNumber() {
				a.report(asmPos{}, false, "the value of symbol '%s' is not an address or a constant", s.name)
				continue
			}
			o.special, o.value = elf.SHN_ABS, uint64(v.n+n)
		case asmCommon:
			o.special, o.size, o.value = elf.SHN_COMMON, b.common[0], b.common[1]
			if o.typ == elf.STT_NOTYPE {
				o.typ = elf.STT_OBJECT
			}
		}
		size := s.size
		if size == nil && b != s {
			size = b.size
		}
		if size != nil {
			v, state := size.eval()
			if state != asmEvalDone || !v.isNumber() {
				a.report(asmPos{}, false, "the size of '%s' is not a constant", s.name)
				continue
			}
			o.size = uint64(v.n)
		}
		if o.bind == elf.STB_LOCAL {
			if b.kind == asmUndefined {
				o.bind = elf.STB_GLOBAL
			} else {
				l.locals = append(l.locals, o)
				continue
			}
		}
		l.globals = append(l.globals, o)
	}
	for i, g := range l.groups {
		// The signature is a symbol of the file, or one of the group's section,
		// which is the first after the null one and the other groups.
		if s := a.symbols[g.name]; s != nil && s.out != nil {
			g.sig = s.out
			continue
		}
		g.sig = &relSym{name: g.name, special: elf.SectionIndex(i + 1)}
		l.locals = append(l.locals, g.sig)
	}
}

// assembleObject assembles a source to the bytes of an object. The messages,
// errors and warnings, are returned with or without it. debug asks for debug
// information.
func assembleObject(src *asmSource, debug bool) ([]byte, string) {
	a := newAssembler(targetSystem.format)
	if a.mac != nil {
		a.mac.file = true
		a.begin(a.sec)
	}
	if debug {
		a.forDebug(src.name)
	}
	a.options()
	a.run(src)
	if debug {
		a.readyDebug()
	}
	a.finish()
	if debug && !a.failed() {
		a.makeDebug()
	}
	var out []byte
	if !a.failed() {
		l := &relLinker{}
		a.addTo(l)
		if !a.failed() {
			var err error
			if out, err = l.write(); err == nil && a.mac != nil {
				out, err = machoFromELF(out, nil, a.machoNotes())
			}
			if err != nil {
				a.report(asmPos{}, false, "%v", err)
			}
		}
	}
	if a.failed() || asmOpts.fatalWarnings && len(a.diags) > 0 {
		out = nil
	}
	return out, a.messages()
}
