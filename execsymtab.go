package main

import (
	"bytes"
	"cmp"
	"debug/elf"
	"encoding/binary"
	"slices"
	"strings"
)

// execsymtab.go: the symbol table of an executable or a shared library,
// .symtab, with its names in .strtab. Nothing that runs the program reads it:
// gdb, valgrind, perf, nm and objdump name a function by it, and strip takes it
// away. The two sections follow the last loaded byte of the file, before the
// names of the sections and the section headers.
//
// The table has, as GNU ld writes them, the symbols that are local to a file,
// in the order of the files of the link, and then those that are not, each
// with the binding, the type, the size and the visibility that its object
// gives it. The names that begin with ".L" are the assembler's own and stay
// out, and so do the symbols of sections. What the linker itself supplies
// comes first in each part: its routines (muslprims.go and the like), each as
// a function that ends where the next one begins, and the names of places of
// the layout. A routine or a place that no object refers to is local.
//
// -s and -Wl,--strip-all leave the table out; -Wl,-x and -Wl,--discard-all
// leave out the symbols that are local.

// symKeep says which symbols the output gets.
type symKeep int

const (
	symAll    symKeep = iota // all but the assembler's
	symGlobal                // -x: none that is local to a file
	symNone                  // -s: no symbol table
)

// keepSyms is what the options say about the symbols of the output.
func (o *options) keepSyms() symKeep {
	switch {
	case o.strip:
		return symNone
	case o.discardAll:
		return symGlobal
	}
	return symAll
}

// noDebug reports whether the output has no sections for a debugger.
func (o *options) noDebug() bool { return o.strip || o.stripDebug }

// outSym is a symbol of the output.
type outSym struct {
	name       string
	addr, size uint64
	bind       elf.SymBind
	typ        elf.SymType
	vis        elf.SymVis
	abs        bool // addr is a number and not an address
	tls        bool // addr is in the template of the thread-local storage
}

// outSymtab is what the symbol table of an output is made of. tlsStart is the
// address of the template of the thread-local storage: the value of a
// thread-local symbol is its distance from there.
type outSymtab struct {
	syms     []outSym
	tlsStart uint64
}

// An ownRoutine is a routine of the linker: its first word in the code and the
// number of its words.
type ownRoutine struct {
	name        string
	word, words int
}

// routines lists the labels that the code has so far, which is the code of the
// linker if no object has been added yet, without those that are local to a
// routine. Each one ends where the next begins, and the last at the end.
func (cb *codeBuilder) routines() []ownRoutine {
	var out []ownRoutine
	seen := map[string]bool{}
	for _, name := range cb.labelLog {
		if strings.HasPrefix(name, ".L") || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, ownRoutine{name: name, word: cb.labels[name]})
	}
	slices.SortStableFunc(out, func(a, b ownRoutine) int { return a.word - b.word })
	end := len(cb.instrs)
	for i := len(out) - 1; i >= 0; i-- {
		if i+1 < len(out) && out[i+1].word == out[i].word {
			out[i].words = out[i+1].words // another name of the same routine
			continue
		}
		out[i].words = end - out[i].word
		end = out[i].word
	}
	return out
}

// keepLocal reports whether a symbol that is local to an object goes into the
// symbol table of the output.
func keepLocal(sym lnkSym) bool {
	return sym.binding == elf.STB_LOCAL && sym.name != "" && sym.typ != elf.STT_SECTION &&
		!strings.HasPrefix(sym.name, ".L")
}

// staticSymbols lists the symbols of a static executable. own are the routines
// of the linker, in code at codeBase; symVA has the address of every name that
// is not local, realDef and weakDef the object that defines it, commons the
// tentative definitions that became storage. va gives the address of a symbol
// of an object that a section defines.
func staticSymbols(objs []*objFile, own []ownRoutine, codeBase uint64, symVA map[string]uint64,
	realDef, weakDef map[string]*objFile, commons map[string]commonInfo,
	va func(*objFile, lnkSym) (uint64, bool), keep symKeep) []outSym {
	// What the objects refer to and do not define.
	refVis := map[string]elf.SymVis{}
	var refs []string
	for _, obj := range objs {
		for _, sym := range obj.syms {
			if !isUndefRef(sym) {
				continue
			}
			if vis, ok := refVis[sym.name]; ok {
				refVis[sym.name] = strictest(vis, sym.vis)
				continue
			}
			refVis[sym.name] = sym.vis
			refs = append(refs, sym.name)
		}
	}
	inObject := func(name string) bool {
		_, tentative := commons[name]
		return realDef[name] != nil || weakDef[name] != nil || tentative
	}

	var locals, globals []outSym
	listed := map[string]bool{}
	global := func(s outSym) {
		if !listed[s.name] {
			listed[s.name] = true
			globals = append(globals, s)
		}
	}
	// The linker's own.
	isLabel := map[string]bool{}
	for _, r := range own {
		isLabel[r.name] = true
		s := outSym{name: r.name, addr: codeBase + uint64(r.word)*4, size: uint64(r.words) * 4, typ: elf.STT_FUNC}
		_, referred := refVis[r.name]
		if (referred || r.name == muslEntry) && !inObject(r.name) && symVA[r.name] == s.addr {
			s.bind, s.vis = elf.STB_GLOBAL, refVis[r.name]
			global(s)
		} else if keep == symAll {
			locals = append(locals, s)
		}
	}
	for _, name := range refs {
		if addr, ok := symVA[name]; ok && !isLabel[name] && !inObject(name) {
			global(outSym{name: name, addr: addr, bind: elf.STB_GLOBAL, vis: refVis[name]})
		}
	}
	// Those of the objects.
	for _, obj := range objs {
		for _, sym := range obj.syms {
			local := keepLocal(sym)
			switch {
			case sym.name == "" || sym.secName == "" || sym.secName == "COMMON":
				continue
			case local && keep != symAll:
				continue
			case local:
			case sym.binding == elf.STB_GLOBAL && realDef[sym.name] == obj:
			case sym.binding == elf.STB_WEAK && weakDef[sym.name] == obj:
			default:
				continue
			}
			addr, ok := va(obj, sym)
			if !ok {
				continue
			}
			s := outSym{name: sym.name, addr: addr, size: sym.size, bind: sym.binding, typ: sym.typ, vis: sym.vis,
				abs: sym.secName == absSection, tls: sym.chunk != nil && sym.chunk.tls}
			if local {
				locals = append(locals, s)
			} else {
				global(s)
			}
		}
	}
	for _, obj := range objs {
		for _, sym := range obj.syms {
			if ci, ok := commons[sym.name]; ok && sym.secName == "COMMON" && sym.binding == elf.STB_GLOBAL {
				global(outSym{name: sym.name, addr: symVA[sym.name], size: ci.size, bind: elf.STB_GLOBAL, typ: elf.STT_OBJECT, vis: sym.vis})
			}
		}
	}
	return append(locals, globals...)
}

// outSymbols lists the symbols of the output of a dynamic link.
func (l *dynLinker) outSymbols(keep symKeep) []outSym {
	var locals, globals []outSym
	entry := ""
	if l.d.entry != "" || l.d.executable() {
		entry = cmp.Or(l.d.entry, muslEntry)
	}
	isLabel := map[string]bool{}
	for _, r := range l.own {
		isLabel[r.name] = true
		s := outSym{name: r.name, addr: l.codeBase + uint64(r.word)*4, size: uint64(r.words) * 4, typ: elf.STT_FUNC}
		d := l.syms[r.name]
		switch {
		case d != nil && d.label:
			s.bind, s.vis = elf.STB_GLOBAL, d.vis
			globals = append(globals, s)
		case r.name == entry && (d == nil || !d.here()):
			s.bind = elf.STB_GLOBAL
			globals = append(globals, s)
		case keep == symAll:
			locals = append(locals, s)
		}
	}
	define := func(s *dynSym, name string, bind elf.SymBind) outSym {
		out := outSym{name: name, addr: l.addr(s), size: s.size, bind: bind, typ: s.typ, vis: s.vis, abs: s.abs, tls: s.thread}
		if s.common {
			out.size = s.chunk.size
		}
		return out
	}
	// The places of the layout, which no object defines.
	for _, s := range l.order {
		if s.value != nil && s.obj == nil {
			globals = append(globals, define(s, s.name, elf.STB_GLOBAL))
		}
	}
	for _, obj := range l.objs {
		for i, sym := range obj.syms {
			s := l.bySym[obj][i]
			if s == nil || !keepLocal(sym) || keep != symAll || s.obj != obj {
				continue
			}
			locals = append(locals, define(s, sym.name, elf.STB_LOCAL))
		}
	}
	for _, s := range l.order {
		if !s.here() || s.lib != nil || s.pltAddr || s.label && isLabel[s.name] || s.value != nil && s.obj == nil {
			continue
		}
		name, bind := s.name, elf.STB_GLOBAL
		switch {
		case s.version != "" && s.hidden:
			name += "@" + s.version
		case s.version != "":
			name += "@@" + s.version
		}
		if s.weak {
			bind = elf.STB_WEAK
		}
		globals = append(globals, define(s, name, bind))
	}
	return append(locals, globals...)
}

// symbolSection returns the index of the section that a symbol at addr belongs
// to: the one that has the address, or else the one before it, since the name
// of the end of a section is past it. A thread-local symbol belongs to a
// section of the template, whose part of zeros has addresses that it does not
// take up.
func symbolSection(headers []elf.Section64, addr uint64, tls bool) uint16 {
	const none = -1
	before, first := none, none
	for i, h := range headers {
		isTLS := elf.SectionFlag(h.Flags)&elf.SHF_TLS != 0
		if i == 0 || elf.SectionFlag(h.Flags)&elf.SHF_ALLOC == 0 || tls && !isTLS ||
			!tls && isTLS && elf.SectionType(h.Type) == elf.SHT_NOBITS {
			continue
		}
		if addr >= h.Addr && addr < h.Addr+h.Size {
			return uint16(i)
		}
		if first == none {
			first = i
		}
		if h.Addr <= addr && (before == none || h.Addr >= headers[before].Addr) {
			before = i
		}
	}
	switch {
	case before != none:
		return uint16(before)
	case first != none:
		return uint16(first)
	}
	return uint16(elf.SHN_ABS)
}

// symbolTable returns the contents of .symtab and of .strtab for the symbols,
// of which the local ones come first, and the index of the first one that is
// not local. headers are those of the sections of the output.
func symbolTable(t *outSymtab, headers []elf.Section64) (symtab, strtab []byte, firstGlobal uint32) {
	le := binary.LittleEndian
	strtab = []byte{0}
	strOff := map[string]uint32{"": 0}
	symtab = make([]byte, 24, 24*(len(t.syms)+1))
	firstGlobal = uint32(len(t.syms) + 1)
	for i, s := range t.syms {
		if s.bind != elf.STB_LOCAL && firstGlobal > uint32(i+1) {
			firstGlobal = uint32(i + 1)
		}
		off, ok := strOff[s.name]
		if !ok {
			off = uint32(len(strtab))
			strOff[s.name] = off
			strtab = append(append(strtab, s.name...), 0)
		}
		typ, value := s.typ, s.addr
		shndx := uint16(elf.SHN_ABS)
		switch {
		case s.abs:
		case s.tls:
			shndx = symbolSection(headers, s.addr, true)
			value -= t.tlsStart
			if typ == elf.STT_NOTYPE || typ == elf.STT_OBJECT {
				typ = elf.STT_TLS
			}
		default:
			shndx = symbolSection(headers, s.addr, false)
		}
		var raw [24]byte
		le.PutUint32(raw[0:], off)
		raw[4], raw[5] = byte(s.bind)<<4|byte(typ)&0xf, byte(s.vis)
		le.PutUint16(raw[6:], shndx)
		le.PutUint64(raw[8:], value)
		le.PutUint64(raw[16:], s.size)
		symtab = append(symtab, raw[:]...)
	}
	return symtab, strtab, firstGlobal
}

// fileTail returns what follows the last loaded byte of the file, at the offset
// at: the debug sections, the symbol table, if there is one, the names of the
// sections and the section headers. headers and names are those of the loaded
// sections, with the null section and its name first. shoff, shnum and
// shstrndx are for the ELF header.
func fileTail(headers []elf.Section64, names []byte, debug []*outDebug, t *outSymtab, at uint64) (tail []byte, shoff uint64, shnum, shstrndx uint16) {
	nameOf := func(name string) uint32 {
		off := uint32(len(names))
		names = append(append(names, name...), 0)
		return off
	}
	pad := func(align uint64) uint64 {
		off := alignUp64(at+uint64(len(tail)), align)
		tail = append(tail, make([]byte, off-at-uint64(len(tail)))...)
		return off
	}
	if len(debug) > 0 {
		size := at
		for _, d := range debug {
			size = alignUp64(size, d.align) + uint64(len(d.data))
		}
		tail = make([]byte, 0, size-at)
	}
	for _, d := range debug {
		off := pad(d.align)
		tail = append(tail, d.data...)
		headers = append(headers, elf.Section64{
			Name: nameOf(d.name), Type: uint32(elf.SHT_PROGBITS), Flags: uint64(d.flags), Off: off, Size: uint64(len(d.data)),
			Addralign: d.align, Entsize: d.entsize,
		})
	}
	if t != nil {
		symtab, strtab, firstGlobal := symbolTable(t, headers)
		off := pad(8)
		tail = append(tail, symtab...)
		headers = append(headers, elf.Section64{
			Name: nameOf(".symtab"), Type: uint32(elf.SHT_SYMTAB), Off: off, Size: uint64(len(symtab)),
			Link: uint32(len(headers) + 1), Info: firstGlobal, Addralign: 8, Entsize: 24,
		})
		headers = append(headers, elf.Section64{
			Name: nameOf(".strtab"), Type: uint32(elf.SHT_STRTAB), Off: at + uint64(len(tail)), Size: uint64(len(strtab)), Addralign: 1,
		})
		tail = append(tail, strtab...)
	}
	shstrtab := elf.Section64{Name: nameOf(".shstrtab"), Type: uint32(elf.SHT_STRTAB), Off: at + uint64(len(tail)), Addralign: 1}
	shstrtab.Size = uint64(len(names))
	headers = append(headers, shstrtab)
	tail = append(tail, names...)
	shoff = pad(8)
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, headers) // to a buffer: no error
	tail = append(tail, b.Bytes()...)
	return tail, shoff, uint16(len(headers)), uint16(len(headers) - 1)
}
