package main

import (
	"cmp"
	"debug/elf"
	"fmt"
	"os"
	"slices"
	"strings"
)

// asmunit.go — the assembler text of a C file: asm at file scope, and asm
// statements that have more than instructions: labels, relocations, other
// sections, macros. One assembler has all the text of the file, so that a name
// or a macro of one asm is known to the others, and the C code and the text
// make one object, in which each sees the local names of the other.
//
// The asm at file scope comes first, in the order of the file, as with gcc -O2.
// Then the C code is generated. A statement is assembled when the code reaches
// it (statement), in the section of its function; the code gets as many words
// as it has bytes. At the end (merge) the object of the C code is taken apart:
// its sections go into the assembler's, with the statements in their places,
// and its symbols and relocations with them. The assembler then finishes as
// with a file. A C file without such text never comes here.

// asmText is the text of one asm of a C file, with its operands.
type asmText struct {
	pos      srcPos
	template string
	pieces   []asmPiece
	place    []asmPlace
}

// write returns the text with the operands in place, and for each byte its
// position in the template.
func (t *asmText) write() (string, []int, *asmError) {
	var text strings.Builder
	var origin []int
	for _, p := range t.pieces {
		s := p.text
		if p.operand >= 0 {
			var ok bool
			if s, ok = t.place[p.operand].text(p.modifier); !ok {
				return "", nil, asmErrorf(p.pos, "operand modifier '%c' of an operand of this kind", p.modifier)
			}
		}
		for i := range len(s) {
			if p.operand < 0 && t.template[p.pos] != '%' {
				origin = append(origin, p.pos+i)
			} else {
				origin = append(origin, p.pos)
			}
		}
		text.WriteString(s)
	}
	return text.String(), origin, nil
}

// message is an error or a warning at an offset of the template.
func (t *asmText) message(at int, kind, msg string) string {
	return t.pos.prefix() + kind + asmMessage(t.template, &asmError{at, msg}) + t.pos.usedIn()
}

// asmErrors are the messages about the asm of a file, with their positions.
type asmErrors []string

func (e asmErrors) Error() string { return strings.Join(e, "\n") }

// asmUnit is the assembler of a C file.
type asmUnit struct {
	a       *assembler
	texts   map[*asmSource]*asmText
	origin  map[*asmSource][]int
	placed  []*asmStatement
	byQuad  map[*Quad]*asmStatement
	targets map[string]asmTarget // the labels of asm gotos (asmgoto.go)
	written int                  // of a.diags, the ones in errs
	errs    asmErrors
}

// asmStatement is an asm statement in the code of a function.
type asmStatement struct {
	section string
	off     uint64 // in that section of the C object
	frag    *asmFrag
	align   uint64
}

func newAsmUnit(file []*asmText) *asmUnit {
	u := &asmUnit{a: newAssembler(targetSystem.format), texts: map[*asmSource]*asmText{}, origin: map[*asmSource][]int{}, byQuad: map[*Quad]*asmStatement{}, targets: map[string]asmTarget{}}
	u.a.unit = true
	for _, t := range file {
		u.run(t)
	}
	if len(u.a.conds) > 0 {
		u.a.report(u.a.conds[0].pos, false, "this .if has no .endif")
		u.a.conds = nil
	}
	for _, sec := range u.a.sections {
		u.a.separate(sec)
	}
	return u
}

// separate begins a new fragment at the end of a section, for what does not
// belong to what is there.
func (a *assembler) separate(sec *asmSection) *asmFrag {
	sub := sec.subsection(0)
	f := &asmFrag{sec: sec}
	sub.frags = append(sub.frags, f)
	return f
}

// run assembles a text at the current place.
func (u *asmUnit) run(t *asmText) {
	text, origin, err := t.write()
	var src *asmSource
	if err == nil {
		if src, err = newAsmSource("", text, targetSystem.format); err != nil && err.pos < len(origin) {
			err.pos = origin[err.pos]
		}
	}
	if err != nil {
		u.errs = append(u.errs, t.message(err.pos, "", err.msg))
		return
	}
	u.texts[src], u.origin[src] = t, origin
	u.a.run(src)
	u.a.ended = false
}

// collect turns the messages of the assembler into those of the C file.
func (u *asmUnit) collect() {
	for _, d := range u.a.diags[u.written:] {
		pos, in := d.pos, ""
		for pos.src != nil && pos.src.parent.src != nil {
			if in == "" && pos.src.what != "" {
				in = " (in " + pos.src.what + ")"
			}
			pos = pos.src.parent
		}
		t := u.texts[pos.src]
		if t == nil {
			t = &asmText{}
		}
		at, origin := pos.off, u.origin[pos.src]
		if at < len(origin) {
			at = origin[at]
		} else if len(origin) > 0 {
			at = origin[len(origin)-1] + 1
		}
		if !d.warning {
			u.errs = append(u.errs, t.message(at, "", d.msg+in))
		} else if !warnOpts.inhibit {
			fmt.Fprintln(os.Stderr, t.message(at, "warning: ", d.msg+in))
		}
	}
	u.written = len(u.a.diags)
}

// statement assembles the text of the quad at the offset off of a section with
// C code, and returns its size. The code of a function may be generated twice:
// the statement then moves.
func (u *asmUnit) statement(q *Quad, t *asmText, section string, off uint64) uint64 {
	a := u.a
	if s := u.byQuad[q]; s != nil {
		if s.align > 0 && (off-s.off)%s.align != 0 {
			u.errs = append(u.errs, t.message(0, "", "the alignment depends on the size of the function, which is too large"))
		}
		s.off, s.frag.base = off, off
		return s.frag.size
	}
	sec := a.sectionOf(section, elf.SHT_PROGBITS, elf.SHF_ALLOC|elf.SHF_EXECINSTR)
	f := a.separate(sec)
	f.base, f.placed = off, true
	align := sec.align
	sec.align = 1
	a.enter(sec, 0)
	previous := a.previous
	pushed, conds := len(a.pushed), len(a.conds)
	a.statements++
	u.run(t)
	a.statements--
	if len(a.conds) > conds {
		a.report(a.conds[len(a.conds)-1].pos, false, "this .if has no .endif")
		a.conds = a.conds[:conds]
	}
	fail := func(msg string) { u.errs = append(u.errs, t.message(0, "", msg)) }
	switch {
	case a.sec != sec || sec.sub.n != 0:
		fail("the statement ends in another section than it begins in")
		a.enter(sec, 0)
	case len(a.pushed) != pushed:
		fail("the statement has a .pushsection without .popsection")
	case f.tail != nil || sec.frag() != f:
		fail("the size of the statement depends on what is not known here")
	case f.size%4 != 0:
		a.align(4, 0, []byte{0})
	}
	a.pushed, a.previous = a.pushed[:min(pushed, len(a.pushed))], previous
	s := &asmStatement{section, off, f, sec.align}
	sec.align = max(sec.align, align)
	u.byQuad[q] = s
	u.placed = append(u.placed, s)
	a.separate(sec)
	return f.size
}

// sectionOf is the section of that name, a new one with the type and flags if
// there is none.
func (a *assembler) sectionOf(name string, typ elf.SectionType, flags elf.SectionFlag) *asmSection {
	for _, sec := range a.sections {
		if sec.name == name && sec.unique < 0 && sec.group == nil {
			return sec
		}
	}
	sec := a.newSection(name)
	sec.typ, sec.flags = typ, flags
	if a.mac != nil {
		a.macSectionOf(sec)
	}
	return sec
}

// asmLink is a relocation of the C code: against a symbol, or a place.
type asmLink struct {
	typ    uint32
	sym    *asmSym
	to     asmLoc
	addend int64
}

// merge puts the object of the C code into the assembler and returns the whole.
func (u *asmUnit) merge(object []byte) ([]byte, error) {
	a := u.a
	if u.collect(); len(u.errs) > 0 {
		return nil, u.errs
	}
	c := &relLinker{byKey: map[relKey]*relSection{}, byName: map[string]*relSym{}, propertyKept: true}
	if err := c.add("the C code", object); err != nil {
		return nil, err
	}

	// Sections: the text of other sections, then the C code with the
	// statements in it. parts are the fragments of a section of the C object
	// by their places there.
	type part struct {
		off  uint64
		frag *asmFrag
	}
	parts := map[*relSection][]part{}
	for _, from := range c.sections {
		sec := a.sectionOf(from.name, from.typ, from.flags)
		if from.name == noteGNUStack {
			sec.flags |= from.flags
			continue
		}
		if from.size == 0 {
			parts[from] = []part{{0, a.separate(sec)}}
			continue
		}
		if sec.typ != from.typ {
			return nil, asmErrors{fmt.Sprintf("gaston: section '%s' of an asm has another type than that of the C code", from.name)}
		}
		if len(sec.subsection(0).frags) == 1 && sec.subsection(0).frags[0].size == 0 {
			sec.entsize = from.entsize
		}
		sec.flags |= from.flags
		sec.align = max(sec.align, from.align)
		sub := sec.subsection(0)
		var here []*asmStatement
		for _, s := range u.placed {
			if s.section == from.name {
				here = append(here, s)
			}
		}
		slices.SortStableFunc(here, func(x, y *asmStatement) int { return cmp.Compare(x.off, y.off) })
		sub.frags = slices.DeleteFunc(sub.frags, func(f *asmFrag) bool { return f.placed })
		a.separate(sec).tail = &asmTail{kind: asmTailAlign, align: sec.align}
		at := uint64(0)
		code := func(to uint64) {
			f := a.separate(sec)
			f.size = to - at
			if from.typ != elf.SHT_NOBITS {
				f.data = from.data[at:to:to]
			}
			if from.flags&elf.SHF_EXECINSTR != 0 && f.size > 0 {
				sec.code = true
				sec.marks = append(sec.marks, asmMark{asmLoc{frag: f}, 'x'})
			}
			parts[from] = append(parts[from], part{at, f})
		}
		for _, s := range here {
			code(s.off)
			parts[from] = append(parts[from], part{s.off, s.frag})
			sub.frags = append(sub.frags, s.frag)
			at = s.off + s.frag.size
		}
		code(from.size)
		a.separate(sec)
	}
	loc := func(sec *relSection, off uint64) asmLoc {
		ps := parts[sec]
		i, found := slices.BinarySearchFunc(ps, off, func(p part, off uint64) int { return cmp.Compare(p.off, off) })
		for found && i+1 < len(ps) && ps[i+1].off == off {
			i++ // what is behind a statement without bytes
		}
		if !found {
			i--
		}
		return asmLoc{ps[i].frag, off - ps[i].off}
	}

	// Symbols.
	syms := map[*relSym]*asmSym{}
	fromC := map[*asmSym]bool{}
	for _, s := range slices.Concat(c.locals, c.globals) {
		name := s.name
		if a.mac != nil {
			name = machoName(name) // as the text writes the symbol
		}
		t := a.symbol(name)
		if fromC[t] {
			// Two local names of the C code.
			t = &asmSym{asm: a, name: name}
			a.order = append(a.order, t)
		}
		fromC[t] = true
		if syms[s] = t; a.mac != nil {
			t.fromC = s.name
		}
		if s.defined() || s.common() {
			if t.kind != asmUndefined || t.weakref != nil {
				a.report(t.pos, false, "symbol '%s' is defined in the C code too", name)
				continue
			}
			if s.common() {
				t.kind, t.common = asmCommon, [2]uint64{s.size, s.value}
			} else {
				t.kind, t.loc = asmLabelSym, loc(s.section, s.value)
			}
			if t.size == nil && s.size > 0 {
				t.size = &asmExpr{n: int64(s.size)}
			}
			t.keep = true
		}
		if !t.bound && (t.kind == asmUndefined || t.kind == asmCommon || s.defined()) {
			t.bound, t.bind = true, s.bind
		}
		if t.typ == elf.STT_NOTYPE {
			t.typ = s.typ
		}
		t.other |= s.other & 3
	}

	if err := u.defineTargets(c.sections, loc); err != nil {
		return nil, err
	}

	// Relocations.
	for _, from := range c.sections {
		for _, r := range from.relas {
			l := &asmLink{typ: r.typ, addend: r.addend}
			switch {
			case r.sym != nil:
				l.sym = syms[r.sym]
			case r.section != nil && r.addend >= 0 && uint64(r.addend) <= r.section.size:
				l.to, l.addend = loc(r.section, uint64(r.addend)), 0
			default:
				return nil, fmt.Errorf("a relocation of the C code against the section %s", from.name)
			}
			a.fixups = append(a.fixups, &asmFixup{loc: loc(from, r.offset), link: l})
		}
	}

	a.finish()
	l := &relLinker{}
	if !a.failed() {
		a.addTo(l)
	}
	if u.collect(); len(u.errs) > 0 {
		return nil, u.errs
	}
	return l.write()
}

// notes is what the text says of the object file in the terms of Mach-O, nil
// for another target.
func (u *asmUnit) notes() *machoNotes {
	if u.a.mac == nil {
		return nil
	}
	return u.a.machoNotes()
}

// asmText leaves room for an asm statement that the assembler of the file has.
func (g *elfGen) asmText(q *Quad, t *asmText) {
	section := g.fn.SectionName
	if section == "" {
		section = ".text"
	}
	g.asmTargets(q, t, section)
	for n := g.unit.statement(q, t, section, uint64(len(g.cb.instrs))*4); n >= 4; n -= 4 {
		g.cb.emit(encNOP())
	}
	g.cb.peepholeBarrier = true // it may have a label
}

// objectError is the message for an error of genObjectFile. That of an asm has
// its place in the file already.
func objectError(err error) string {
	if e, ok := err.(asmErrors); ok {
		return e.Error()
	}
	return "gaston: " + err.Error()
}
