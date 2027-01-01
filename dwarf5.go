package main

import (
	"encoding/binary"
	"path"
	"strings"
)

// dwarf5.go: the debug information in an object file of C code, for -g.
//
// It is DWARF 5 in the sections that gcc 13 uses for it. The entries are a tree
// (die) that is written at once, so an entry can name one that comes later.
// Every address and every distance in another section has a relocation, for
// GNU ld and for gaston's linker. macho.go takes the relocations between debug
// sections out again: an object file of macOS has none.
//
// Nothing in it depends on the time or on the machine, other than the working
// directory, which -fdebug-prefix-map replaces.

// debugOut is a debug section of the object file.
type debugOut struct {
	sec   dwarfSec
	data  []byte
	relas []debugRela
}

// debugRela is a place in a debug section that the linker sets: a distance of
// 4 bytes in another debug section, or an address, which has 8.
type debugRela struct {
	off uint64
	to  debugPlace
}

// debugPlace is off bytes behind the start of a debug section or, if sec is
// dwarfNone, of a section of code, by its number (objgen.go). If symbol is not
// "", it is the address of that variable.
type debugPlace struct {
	sec    dwarfSec
	code   int
	off    uint64
	symbol string
}

// elfName is the name of the section in an object file of Linux.
func (s dwarfSec) elfName() string {
	if s == dwarfStrOffs {
		return ".debug_str_offsets"
	}
	return "." + strings.TrimPrefix(s.String(), "__")
}

func (o *debugOut) byte(v ...byte) { o.data = append(o.data, v...) }
func (o *debugOut) u16(v uint16)   { o.data = binary.LittleEndian.AppendUint16(o.data, v) }
func (o *debugOut) u32(v uint32)   { o.data = binary.LittleEndian.AppendUint32(o.data, v) }
func (o *debugOut) u64(v uint64)   { o.data = binary.LittleEndian.AppendUint64(o.data, v) }
func (o *debugOut) uleb(v uint64)  { o.data = binary.AppendUvarint(o.data, v) }
func (o *debugOut) sleb(v int64)   { o.data = append(o.data, asmLEB(v, true, 0)...) }
func (o *debugOut) str(s string)   { o.data = append(append(o.data, s...), 0) }

// place writes an address or a distance, which a relocation sets.
func (o *debugOut) place(to debugPlace) {
	o.relas = append(o.relas, debugRela{uint64(len(o.data)), to})
	if to.sec == dwarfNone {
		o.u64(0)
	} else {
		o.u32(0)
	}
}

// length begins a unit with its length, which end sets.
func (o *debugOut) length() (end func()) {
	at := len(o.data)
	o.u32(0)
	return func() { binary.LittleEndian.PutUint32(o.data[at:], uint32(len(o.data)-at-4)) }
}

// debugWriter is the debug information of a file while it is made.
type debugWriter struct {
	secs    [dwarfSecs]debugOut
	strings [dwarfSecs]map[string]uint64 // where a string is in dwarfStr and dwarfLineStr
	abbrevs map[string]uint64            // the codes, by what the table has of them
	refs    []dieRef                     // to entries, set when all have their places
	files   map[string]uint64
	dirs    map[string]uint64
	names   []debugFile
	paths   []string
	types   debugTypes
	globals map[string]*IRGlobal  // the variables of file scope, by name
	nested  map[string]placedFunc // the nested functions that have no entry yet, by the compiler's names
	key     []byte                // of write, to use again
}

type debugFile struct {
	name string
	dir  uint64
}

// die is an entry of the debug information.
type die struct {
	tag      uint64
	attrs    []dieAttr
	children []*die
	at       uint32 // where it is in the unit, once it is written
}

// dieAttr is an attribute and its value: a number, a string, a place, another
// entry, or the bytes of an expression, in which the address of the variable
// str follows the first byte if str is not "".
type dieAttr struct {
	attr, form uint64
	num        uint64
	str        string
	to         debugPlace
	die        *die
	expr       []byte
}

type dieRef struct {
	at int
	to *die
}

func (d *die) num(attr, form, v uint64) {
	d.attrs = append(d.attrs, dieAttr{attr: attr, form: form, num: v})
}
func (d *die) flag(attr uint64) { d.num(attr, dwFormFlagPresent, 0) }
func (d *die) place(attr, form uint64, to debugPlace) {
	d.attrs = append(d.attrs, dieAttr{attr: attr, form: form, to: to})
}

// expr adds an expression, such as the place of a variable. If symbol is not
// "", the 8 bytes behind the first one are its address.
func (d *die) expr(attr uint64, expr []byte, symbol string) {
	d.attrs = append(d.attrs, dieAttr{attr: attr, form: dwFormExprloc, expr: expr, str: symbol})
}

// string adds a string: in the entry itself if it is no longer than the
// distance that would stand for it.
func (d *die) string(attr uint64, s string) {
	form := uint64(dwFormStrp)
	if len(s) < 4 {
		form = dwFormString
	}
	d.attrs = append(d.attrs, dieAttr{attr: attr, form: form, str: s})
}

func (d *die) child(tag uint64) *die {
	c := &die{tag: tag}
	d.children = append(d.children, c)
	return c
}

// stringAt returns where s is in a section of strings.
func (w *debugWriter) stringAt(sec dwarfSec, s string) debugPlace {
	at, ok := w.strings[sec][s]
	if !ok {
		if w.strings[sec] == nil {
			w.strings[sec] = map[string]uint64{}
		}
		at = uint64(len(w.secs[sec].data))
		w.strings[sec][s] = at
		w.secs[sec].str(s)
	}
	return debugPlace{sec: sec, off: at}
}

// write writes the entry and those in it.
func (w *debugWriter) write(d *die) {
	info := &w.secs[dwarfInfo]
	d.at = uint32(len(info.data))
	key := binary.AppendUvarint(w.key[:0], d.tag)
	if len(d.children) > 0 {
		key = append(key, 1)
	} else {
		key = append(key, 0)
	}
	for _, a := range d.attrs {
		key = binary.AppendUvarint(binary.AppendUvarint(key, a.attr), a.form)
	}
	w.key = key
	code, ok := w.abbrevs[string(key)]
	if !ok {
		code = uint64(len(w.abbrevs) + 1)
		w.abbrevs[string(key)] = code
		table := &w.secs[dwarfAbbrev]
		table.uleb(code)
		table.byte(key...)
		table.byte(0, 0)
	}
	info.uleb(code)
	for _, a := range d.attrs {
		switch a.form {
		case dwFormFlagPresent:
		case dwFormData1:
			info.byte(byte(a.num))
		case dwFormData2:
			info.u16(uint16(a.num))
		case dwFormData4:
			info.u32(uint32(a.num))
		case dwFormUdata:
			info.uleb(a.num)
		case dwFormSdata:
			info.sleb(int64(a.num))
		case dwFormString:
			info.str(a.str)
		case dwFormStrp:
			info.place(w.stringAt(dwarfStr, a.str))
		case dwFormAddr, dwFormSecOffset:
			info.place(a.to)
		case dwFormRef4:
			w.refs = append(w.refs, dieRef{len(info.data), a.die})
			info.u32(0)
		case dwFormExprloc:
			info.uleb(uint64(len(a.expr)))
			if a.str != "" {
				info.relas = append(info.relas, debugRela{uint64(len(info.data)) + 1, debugPlace{symbol: a.str}})
			}
			info.byte(a.expr...)
		default:
			panic("debugWriter: a form that is not written")
		}
	}
	if len(d.children) > 0 {
		for _, c := range d.children {
			w.write(c)
		}
		info.byte(0)
	}
}

// file returns the number of a source file in the table of lines.
func (w *debugWriter) file(name string) uint64 {
	n, ok := w.files[name]
	if !ok {
		dir, base := path.Split(remapPath(debugPrefixes, name))
		if len(dir) > 1 {
			dir = dir[:len(dir)-1]
		}
		n = uint64(len(w.names))
		w.files[name] = n
		w.names = append(w.names, debugFile{base, w.dir(dir)})
	}
	return n
}

func (w *debugWriter) dir(name string) uint64 {
	n, ok := w.dirs[name]
	if !ok {
		n = uint64(len(w.paths))
		w.dirs[name] = n
		w.paths = append(w.paths, name)
	}
	return n
}

// debugSections makes the debug sections of irp, whose sections of code are
// codes. used are the variables whose address it takes.
func debugSections(irp *IRProgram, codes []*codeBuilder, used map[string]bool) []*debugOut {
	unit := irp.Debug
	w := &debugWriter{abbrevs: map[string]uint64{}, files: map[string]uint64{}, dirs: map[string]uint64{}}
	for i := range w.secs {
		w.secs[i].sec = dwarfSec(i)
	}
	name, dir := remapPath(debugPrefixes, unit.name), remapPath(debugPrefixes, unit.dir)
	// The first directory is the working one, and the first file the one that
	// is compiled. It is there twice, as with gcc: some readers count the
	// files from 1.
	w.dirs[""], w.paths = 0, []string{dir}
	w.names = make([]debugFile, 1)
	w.file(unit.name)
	w.names[0] = w.names[1]

	cu := &die{tag: dwTagCompileUnit}
	cu.string(dwAtProducer, "gaston "+version())
	cu.num(dwAtLanguage, dwFormData1, dwarfLanguage())
	// Not in the strings of the table of lines, where gcc has these two:
	// Apple's linker does not know that form, and crashes for want of a name.
	cu.string(dwAtName, name)
	cu.string(dwAtCompDir, dir)
	w.ranges(cu, codes)
	cu.place(dwAtStmtList, dwFormSecOffset, debugPlace{sec: dwarfLine})
	w.types = debugTypes{unit: unit, defs: irp.StructDefs}
	w.types.open(cu, nil, nil)
	w.fileVars(cu, irp.Globals, used)
	for _, ct := range unit.types.own {
		w.types.of(ct) // also if only its constants are used
	}
	w.functions(cu, codes)
	w.lines(codes)
	if targetSystem.format != formatMachO {
		w.frames(codes) // there it is in __eh_frame, also without -g
	}

	info := &w.secs[dwarfInfo]
	end := info.length()
	info.u16(5)
	info.byte(dwUnitCompile, 8)
	info.place(debugPlace{sec: dwarfAbbrev})
	w.write(cu)
	end()
	for _, r := range w.refs {
		binary.LittleEndian.PutUint32(info.data[r.at:], r.to.at)
	}
	w.secs[dwarfAbbrev].byte(0)

	var outs []*debugOut
	for i := range w.secs {
		if len(w.secs[i].data) > 0 {
			outs = append(outs, &w.secs[i])
		}
	}
	return outs
}

// dwarfLanguage is the number of the C standard in use; DWARF 5 has none for
// one after C11.
func dwarfLanguage() uint64 {
	switch {
	case cStd.version < c99:
		return 0x01 // C89
	case cStd.version < c11:
		return 0x0c // C99
	}
	return 0x1d // C11
}

// ranges says where the code of the file is: one section of it is a range in
// the entry cu, several are a list. The table of address ranges, in which
// some readers look first, has them all.
func (w *debugWriter) ranges(cu *die, codes []*codeBuilder) {
	type span struct {
		at   debugPlace
		size uint64
	}
	var spans []span
	for i, cb := range codes {
		if len(cb.instrs) > 0 {
			spans = append(spans, span{debugPlace{code: i}, uint64(len(cb.instrs)) * 4})
		}
	}
	switch len(spans) {
	case 0:
		return
	case 1:
		cu.place(dwAtLowPC, dwFormAddr, spans[0].at)
		cu.num(dwAtHighPC, dwFormData4, spans[0].size)
	default:
		list := &w.secs[dwarfRnglists]
		end := list.length()
		list.u16(5)
		list.byte(8, 0)
		list.u32(0)
		cu.place(dwAtRanges, dwFormSecOffset, debugPlace{sec: dwarfRnglists, off: uint64(len(list.data))})
		for _, s := range spans {
			list.byte(dwRLEStartLength)
			list.place(s.at)
			list.uleb(s.size)
		}
		list.byte(dwRLEEndOfList)
		end()
	}
	table := &w.secs[dwarfAranges]
	end := table.length()
	table.u16(2)
	table.place(debugPlace{sec: dwarfInfo})
	table.byte(8, 0)
	table.u32(0) // to a multiple of 16
	for _, s := range spans {
		table.place(s.at)
		table.u64(s.size)
	}
	table.u64(0)
	table.u64(0)
	end()
}

// placedFunc is a function in the section of code sec.
type placedFunc struct {
	codeFunc
	sec int
}

// functions adds the entries of the functions. That of a nested one is in the
// block that it is in: a debugger looks there for the names that it does not
// declare itself.
func (w *debugWriter) functions(cu *die, codes []*codeBuilder) {
	var fns, nested []placedFunc
	w.nested = map[string]placedFunc{}
	for i, cb := range codes {
		for _, fn := range cb.funcs {
			switch {
			case fn.fn.Debug == nil:
			case fn.fn.nest != nil && fn.fn.nest.parent != nil:
				nested = append(nested, placedFunc{fn, i})
				w.nested[fn.fn.Debug.made] = placedFunc{fn, i}
			default:
				fns = append(fns, placedFunc{fn, i})
			}
		}
	}
	for _, fn := range fns {
		w.function(cu, fn)
	}
	for _, fn := range nested {
		if name := fn.fn.Debug.made; w.nested[name].fn != nil { // its block has no code
			delete(w.nested, name)
			w.function(cu, fn)
		}
	}
}

// function adds the entry of a function to parent.
func (w *debugWriter) function(parent *die, fn placedFunc) {
	sec := fn.sec
	d, said := parent.child(dwTagSubprogram), fn.fn.Debug
	d.string(dwAtName, said.name)
	if fn.fn.Name != said.made && !fn.fn.IsStatic {
		// Only then, as with gcc: gdb knows the function by this name alone.
		d.string(dwAtLinkageName, symbolName(fn.fn.Name))
	}
	d.num(dwAtDeclFile, dwFormUdata, w.file(said.decl.file))
	d.num(dwAtDeclLine, dwFormUdata, uint64(max(said.decl.line, 0)))
	if !fn.fn.IsStatic {
		d.flag(dwAtExternal)
	}
	d.place(dwAtLowPC, dwFormAddr, debugPlace{code: sec, off: uint64(fn.start) * 4})
	d.num(dwAtHighPC, dwFormData4, uint64(fn.end-fn.start)*4)
	d.expr(dwAtFrameBase, dwBreg(unwindRegX29, 0), "") // not the register itself: gdb compares it with what a static link says
	if said.chained {
		// The frame base of the function around it.
		d.expr(dwAtStaticLink, append(dwFrameVar(said.chain), dwOpDeref), "")
	}
	t := &w.types
	outer, vlas := t.fn, t.vlas
	t.fn, t.vlas, said.outer = said, 0, outer
	t.open(d, said.body, said.params)
	if !said.typ.NoProto {
		d.flag(dwAtPrototyped)
	}
	w.types.ref(d, said.typ.Ret)
	for _, p := range said.params {
		w.variable(d, dwTagFormalParameter, p)
	}
	if said.typ.Variadic {
		d.child(dwTagUnspecifiedParameters)
	}
	w.block(d, sec, said.body)
	t.close()
	t.fn, t.vlas = outer, vlas
}

// The parameters of the program of lines, as gcc's assembler has them.
const (
	lineBase   = -5
	lineRange  = 14
	lineOpBase = 13
)

// lines writes the table of lines: for each function a sequence of its own,
// so that a linker may move or drop one.
func (w *debugWriter) lines(codes []*codeBuilder) {
	for _, cb := range codes {
		for _, fn := range cb.funcs {
			for _, l := range fn.lines {
				w.file(l.file) // the table of files comes first
			}
		}
	}
	out := &w.secs[dwarfLine]
	end := out.length()
	out.u16(5)
	out.byte(8, 0)
	endHeader := out.length()
	lineBase := lineBase
	out.byte(4, 1, 1, byte(lineBase), lineRange, lineOpBase)
	out.byte(0, 1, 1, 1, 1, 0, 0, 0, 1, 0, 0, 1) // how many operands each has
	out.byte(1, dwLNCTPath, dwFormLineStrp)
	out.uleb(uint64(len(w.paths)))
	for _, dir := range w.paths {
		out.place(w.stringAt(dwarfLineStr, dir))
	}
	out.byte(2, dwLNCTPath, dwFormLineStrp, dwLNCTDirectoryIndex, dwFormUdata)
	out.uleb(uint64(len(w.names)))
	for _, f := range w.names {
		out.place(w.stringAt(dwarfLineStr, f.name))
		out.uleb(f.dir)
	}
	endHeader()
	for i, cb := range codes {
		for _, fn := range cb.funcs {
			w.lineSequence(out, i, fn)
		}
	}
	end()
}

func (w *debugWriter) lineSequence(out *debugOut, sec int, fn codeFunc) {
	if len(fn.lines) == 0 {
		return
	}
	out.byte(0, 9, dwLNESetAddress)
	out.place(debugPlace{code: sec, off: uint64(fn.start) * 4})
	at, line, file := fn.start, 1, uint64(1)
	for _, l := range fn.lines {
		if f := w.file(l.file); f != file {
			out.byte(dwLNSSetFile)
			out.uleb(f)
			file = f
		}
		if l.body {
			out.byte(dwLNSSetPrologueEnd)
		}
		step := l.line - line
		if step < lineBase || step >= lineBase+lineRange {
			out.byte(dwLNSAdvanceLine)
			out.sleb(int64(step))
			step = 0
		}
		// One byte that moves both the place and the line and makes the
		// entry, if they are near.
		op := lineOpBase + step - lineBase
		if far := (l.at - at) * lineRange; op+far <= 255 {
			op += far
		} else {
			out.byte(dwLNSAdvancePC)
			out.uleb(uint64(l.at - at))
		}
		out.byte(byte(op))
		at, line = l.at, l.line
	}
	out.byte(dwLNSAdvancePC)
	out.uleb(uint64(fn.end - at))
	out.byte(0, 1, dwLNEEndSequence)
}

// frames writes the table of call frames: an entry that says what holds where
// every function begins, and one for each function with its steps. gaston's own
// functions have one too, as a debugger has to get through them.
func (w *debugWriter) frames(codes []*codeBuilder) {
	out := &w.secs[dwarfFrame]
	for i, cb := range codes {
		for _, fn := range cb.funcs {
			if len(out.data) == 0 {
				out.byte(debugCIE...)
			}
			end := out.length()
			out.place(debugPlace{sec: dwarfFrame})
			out.place(debugPlace{code: i, off: uint64(fn.start) * 4})
			out.u64(uint64(fn.end-fn.start) * 4)
			out.byte(fn.steps.instructions()...)
			for len(out.data)%8 != 0 {
				out.byte(cfaNop)
			}
			end()
		}
	}
}

// debugCIE is the entry of .debug_frame that the others refer to. It is of
// version 4, which DWARF 5 has: an address is of 8 bytes, a place in the code
// counts in bytes and one in the frame in units of -8, the return address is in
// X30, and the caller's stack pointer is the stack pointer. An entry is as long
// as a multiple of an address.
var debugCIE = []byte{20, 0, 0, 0, 0xff, 0xff, 0xff, 0xff, 4, 0, 8, 0, 1, 0x78, unwindRegX30, cfaDefCFA, unwindRegSP, 0,
	cfaNop, cfaNop, cfaNop, cfaNop, cfaNop, cfaNop}
