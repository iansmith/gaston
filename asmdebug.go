package main

import (
	"debug/elf"
	"slices"
	"strings"
)

// asmdebug.go: the debug information of a file of assembly, for -g: the line
// that each instruction is of, and the functions.
//
// Two kinds of text ask for it. One that a person wrote has nothing for a
// debugger, and every instruction is of the line that it is on, as with GNU
// as. One that a compiler wrote with -g says in .loc and .file what the lines
// are, and has the other sections itself: then the table of lines is all that
// is missing.

// asmDebug is what the text gives the debug information.
type asmDebug struct {
	w    *debugWriter
	rows []asmLine
	// own says that the text has .loc, or .file with a number: the lines are
	// those that it says, and no others.
	own     bool
	loc     lineRow // of the last .loc
	pending bool    // and the next instruction is of it
}

// asmLine is a row of the table of lines, and the place that it is of.
type asmLine struct {
	loc asmLoc
	lineRow
}

// forDebug makes the assembler note the lines of the file name.
func (a *assembler) forDebug(name string) {
	a.debug = &asmDebug{w: newDebugWriter(name, workingDir())}
}

// noteLine notes the line of the instruction that comes next.
func (a *assembler) noteLine() {
	d := a.debug
	switch {
	case d == nil:
	case !d.own:
		file, line := a.at.shown().line()
		d.rows = append(d.rows, asmLine{a.loc(), lineRow{file: d.w.file(file), line: line}})
	case d.pending:
		d.rows = append(d.rows, asmLine{a.loc(), d.loc})
		d.pending = false
	}
}

// shown is the place that a debugger shows for p: for the text of a macro its
// call, and for what is repeated where that is written. If .line in such a text
// says another line, it is that.
func (p asmPos) shown() asmPos {
	for p.src.parent.src != nil && p.src.marksTo(p.off) == 0 {
		src, off := p.src, p.off
		if p = src.parent; src.lines == 0 {
			continue
		}
		p.off = src.body
		if n := src.linesTo(off) % src.lines; n > 0 { // the line of the body
			p.off = p.src.breaks[p.src.linesTo(src.body)+n-1] + 1
		}
	}
	return p
}

// takeOver is called when the text says itself what the lines are. What was
// noted before is dropped, as GNU as does.
func (d *asmDebug) takeOver() {
	if !d.own {
		d.own, d.rows = true, nil
		d.w.startFiles()
		d.w.names = d.w.names[:1]
	}
}

// mostDebugFiles is more than the files of a program: the table has an entry
// for each number up to the highest.
const mostDebugFiles = 1 << 20

// number gives a source file its number, for .file.
func (d *asmDebug) number(n int64, dir, name string) *asmError {
	d.takeOver()
	w := d.w
	if n < 0 || n > mostDebugFiles {
		return asmErrorf(0, "%d is no number for a file", n)
	}
	if dir = remapPath(debugPrefixes, dir); n == 0 && dir != "" { // the working directory of the compiler
		w.paths[0], w.dirs[dir] = dir, 0
	}
	if dir == "" {
		dir, name = splitPath(remapPath(debugPrefixes, name))
	}
	for int64(len(w.names)) <= n {
		w.names = append(w.names, debugFile{})
	}
	is := debugFile{name, w.dir(dir)}
	if was := w.names[n]; n > 0 && was.name != "" && was != is {
		return asmErrorf(0, "file number %d is '%s' already", n, was.name)
	}
	w.names[n] = is
	return nil
}

// lineIs is .loc: the next instruction is of that line, and with now also what
// comes before it, as an alignment.
func (a *assembler) lineIs(row lineRow, now bool) *asmError {
	d := a.debug
	d.takeOver()
	if row.file >= uint64(len(d.w.names)) || d.w.names[row.file].name == "" {
		return asmErrorf(0, "no .file gives the number %d", row.file)
	}
	// One that no instruction came after has a row all the same: it may be
	// the place to stop, and the one after it not.
	a.noteLine()
	if d.loc, d.pending = row, true; now {
		a.noteLine()
	}
	return nil
}

// ── the sections ────────────────────────────────────────────────────────────

// debugSection returns the debug section of that kind, nil if there is none.
func (a *assembler) debugSection(kind dwarfSec) *asmSection {
	name := kind.elfName()
	if a.mac != nil {
		name = machoDwarfSegment + "," + kind.String()
	}
	i := slices.IndexFunc(a.sections, func(s *asmSection) bool { return s.name == name })
	if i < 0 {
		return nil
	}
	return a.sections[i]
}

// readyDebug is called before the sections are completed: a text may name
// .debug_line without having it.
func (a *assembler) readyDebug() {
	if a.mac == nil && a.debug.own && a.symbols[dwarfLine.elfName()] != nil && a.debugSection(dwarfLine) == nil {
		a.newSection(dwarfLine.elfName()).typ = elf.SHT_PROGBITS
	}
}

// makeDebug adds the debug information to the sections, which are complete.
func (a *assembler) makeDebug() {
	d, w := a.debug, a.debug.w
	has := func(kind dwarfSec) bool { s := a.debugSection(kind); return s != nil && s.size > 0 }
	made := has(dwarfInfo)
	if has(dwarfLine) || made && !d.own {
		return // the text has it all
	}
	seqs := a.lineSequences()
	if !made {
		if len(seqs) == 0 {
			return
		}
		var spans []debugSpan
		for i, sec := range a.sections {
			if sec.code {
				spans = append(spans, debugSpan{debugPlace{code: i}, sec.size})
			}
		}
		cu := w.unit(dwLangAssembler, spans)
		a.debugFunctions(cu)
		w.finish(cu)
	}
	end := w.lineTable(1) // for macOS an instruction may be anywhere
	for _, s := range seqs {
		w.lineSequence(s.debugSpan, s.rows)
	}
	end()
	a.addDebug(w.sections())
}

// asmSequence is the code of a section, or of a part of it that the linker may
// move, with its lines.
type asmSequence struct {
	debugSpan
	rows []lineRow
}

// lineSequences puts the rows in the order of their places.
func (a *assembler) lineSequences() []asmSequence {
	a.orderFrags()
	bySection := map[*asmSection][]asmLine{}
	for _, r := range a.debug.rows {
		bySection[r.loc.frag.sec] = append(bySection[r.loc.frag.sec], r)
	}
	var seqs []asmSequence
	for i, sec := range a.sections {
		rows := bySection[sec]
		if !sec.code || len(rows) == 0 {
			continue
		}
		slices.SortStableFunc(rows, func(x, y asmLine) int { return compareAsmPlaces(x.loc, 0, y.loc, 0) })
		// Where a linker for macOS may cut the section.
		var cuts []uint64
		if a.mac != nil && a.mac.subsections && sec.atomizable() {
			for _, s := range sec.atoms {
				cuts = append(cuts, s.loc.address())
			}
		}
		for len(rows) > 0 {
			from, end := rows[0].loc.address(), sec.size
			for len(cuts) > 0 && cuts[0] <= from {
				cuts = cuts[1:]
			}
			if len(cuts) > 0 {
				end = cuts[0]
			}
			seq := asmSequence{debugSpan: debugSpan{debugPlace{code: i, off: from}, end - from}}
			for len(rows) > 0 && (rows[0].loc.address() < end || end == sec.size) {
				r := rows[0].lineRow
				r.at = rows[0].loc.address() - from
				rows = rows[1:]
				if n := len(seq.rows); !a.debug.own && n > 0 && seq.rows[n-1].file == r.file && seq.rows[n-1].line == r.line {
					continue
				}
				seq.rows = append(seq.rows, r)
			}
			seqs = append(seqs, seq)
		}
	}
	return seqs
}

// debugFunctions adds the functions to the entry of the file: those that
// .type and .size say are functions. For macOS there are no such directives,
// and every label that the linker sees has an entry, as with clang: Apple's
// dsymutil takes the lines of the code behind one.
func (a *assembler) debugFunctions(cu *die) {
	var unknown *die // the type of what a function returns
	for _, s := range a.order {
		if s.kind != asmLabelSym || !s.loc.frag.sec.code {
			continue
		}
		at := func() debugPlace {
			return debugPlace{code: slices.Index(a.sections, s.loc.frag.sec), off: s.loc.address()}
		}
		if a.mac != nil {
			if !s.isLocalName() && s.pos.src != nil { // and the text has it
				label := cu.child(dwTagLabel)
				label.string(dwAtName, strings.TrimPrefix(s.name, "_"))
				label.place(dwAtLowPC, dwFormAddr, at())
			}
			continue
		}
		if s.typ != elf.STT_FUNC && s.typ != elf.STT_GNU_IFUNC || s.size == nil {
			continue
		}
		size, state := s.size.eval()
		if state != asmEvalDone || !size.isNumber() || size.n <= 0 {
			continue
		}
		if unknown == nil {
			unknown = &die{tag: dwTagUnspecifiedType}
		}
		fn := cu.child(dwTagSubprogram)
		fn.string(dwAtName, s.name)
		if s.binding() != elf.STB_LOCAL {
			fn.flag(dwAtExternal)
		}
		fn.entry(dwAtType, unknown)
		fn.span(debugSpan{at(), uint64(size.n)})
	}
	if unknown != nil {
		cu.children = append(cu.children, unknown)
	}
}

// addDebug puts the debug sections outs into the object, each behind what the
// text has in the section itself.
func (a *assembler) addDebug(outs []*debugOut) {
	to, base := map[dwarfSec]*relSection{}, map[dwarfSec]int64{}
	for _, o := range outs {
		sec := a.debugSection(o.sec)
		if sec == nil {
			sec = a.newDebugSection(o.sec)
		}
		to[o.sec], base[o.sec] = sec.out, int64(len(sec.out.data))
		sec.out.data = append(sec.out.data, o.data...)
		sec.size = uint64(len(sec.out.data))
		sec.out.size = sec.size
	}
	distance, okDist := tgt.asm.dataReloc(4, false)
	address, okAddr := tgt.asm.dataReloc(8, false)
	for _, o := range outs {
		for _, r := range o.relas {
			if r.to.sec == dwarfNone {
				if !okAddr {
					a.report(asmPos{}, false, "there is no 8-byte relocation for debug information")
					return
				}
				to[o.sec].relas = append(to[o.sec].relas, relRela{offset: uint64(base[o.sec]) + r.off, typ: address, section: a.sections[r.to.code].out, addend: int64(r.to.off)})
				continue
			}
			if !okDist {
				a.report(asmPos{}, false, "there is no 4-byte relocation for debug information")
				return
			}
			to[o.sec].relas = append(to[o.sec].relas, relRela{offset: uint64(base[o.sec]) + r.off, typ: distance, section: to[r.to.sec], addend: base[r.to.sec] + int64(r.to.off)})
		}
	}
}

func (a *assembler) newDebugSection(kind dwarfSec) *asmSection {
	var sec *asmSection
	if a.mac != nil {
		sec = a.macSection(machoSectionKind{seg: machoDwarfSegment, name: kind.String(), flags: machoSecAttrDebug})
		sec.began = true // without the label that begin gives it
		a.mac.began = append(a.mac.began, sec)
	} else if sec = a.newSection(kind.elfName()); kind == dwarfStr || kind == dwarfLineStr {
		sec.flags, sec.entsize = elf.SHF_MERGE|elf.SHF_STRINGS, 1
	}
	sec.typ = elf.SHT_PROGBITS
	sec.out = &relSection{name: sec.name, typ: sec.typ, flags: sec.flags, align: 1, entsize: sec.entsize}
	return sec
}
