package main

import (
	"os"
	"slices"
	"strings"
)

// debugline.go: which source line the code is of, for -g.
//
// The generator of IR knows the position of every statement and expression
// (irGen.pos). With -g it notes beside the quads, in IRFunc.Debug, where the
// line changes; the quads are the same with and without, and so is the code.
// The code generator turns the numbers of quads into places in the code
// (codeFunc), and dwarf5.go writes them.
//
// A use of a macro is on the line that the program has it on, not on that of
// its definition, as with gcc and clang.

// debugInfo (-g) asks for debug information in object files. debugBrief (-g1)
// asks for less of it: the lines, the functions and the names of the variables
// of the file, with no type and nothing of what is in a function.
var debugInfo, debugBrief bool

// prefixMap is OLD=NEW of -fdebug-prefix-map and -ffile-prefix-map.
type prefixMap struct{ from, to string }

// debugPrefixes change the names of files and directories in the debug
// information, macroPrefixes those in __FILE__.
var debugPrefixes, macroPrefixes []prefixMap

// remapPath applies the last of maps whose old name path begins with, as gcc
// does.
func remapPath(maps []prefixMap, path string) string {
	for i := len(maps) - 1; i >= 0; i-- {
		if rest, ok := strings.CutPrefix(path, maps[i].from); ok {
			return maps[i].to + rest
		}
	}
	return path
}

// unitDebug is what the debug information says of the whole file.
type unitDebug struct {
	name  string // as the command has it
	dir   string // the working directory
	types sourceTypes
}

// linePos is a source line.
type linePos struct {
	file string
	line int
}

// lineOf is the line that a debugger shows for pos.
func lineOf(pos srcPos) linePos {
	if pos.call != nil {
		pos = pos.call.pos
	}
	return linePos{pos.file, pos.line}
}

// funcDebug is what the debug information says of a function.
type funcDebug struct {
	name string  // in the source
	made string  // the compiler's name for it; if the symbol has another, an asm label gave it
	decl linePos // of its definition
	end  linePos // of the brace that closes it; line 0 if that is not known
	// lines are the changes of the source line, by the number of the first
	// quad. What is before the first of them is of the line decl.
	lines    []quadLine
	entry    int     // if not 0, the quad before which the parameters get their types (enterBody)
	pending  bool    // a statement has begun, and no quad is of it yet
	label    bool    // a label has come since the last quad
	returned bool    // the last quad but for labels is a return
	labelled linePos // of the statement that the last label is of

	// The type and the variables (debugtypes.go).
	typ    *FuncType
	params []*debugVar
	body   *debugBlock    // the outermost block
	open   []*debugBlock  // of the code that is being generated, innermost last
	sizes  map[string]int // where the sizes of variable length arrays are in the frame
	// Of a nested function: whether it keeps the frame base of the function
	// around it in its own frame, and where.
	chain   int
	chained bool
	outer   *funcDebug
}

type quadLine struct {
	quad int
	linePos
}

// begin notes that a statement begins, for finish at its end.
func (d *funcDebug) begin() (outer bool) {
	if d != nil {
		outer, d.pending = d.pending, true
	}
	return outer
}

// finish ends a statement. One that has no code, such as a declaration, leaves
// it to the statement around it whether that has begun.
func (d *funcDebug) finish(outer bool) {
	if d != nil && d.pending {
		d.pending = outer
	}
}

// note says that q, the next quad, with the number i, is of the line at pos.
func (d *funcDebug) note(i int, q Quad, pos srcPos) {
	at := lineOf(pos)
	switch q.Op {
	case IREnter:
		return
	case IRLabel:
		// What is behind it has an entry of its own in the table of lines
		// even on the same line: a debugger that arrives there from another
		// line stops only at the place of an entry.
		d.label, d.labelled = true, at
		return
	case IRJump:
		// A jump that is not what a statement begins with closes the one
		// before it, as at the end of a loop's body or of the first branch
		// of an if. On a line of its own it would take a debugger back to
		// the head of the statement. But what is before it can be the end
		// of the function: behind "if (x) return;" it is of the line of
		// that if, which is where a debugger comes from.
		if !d.pending {
			if !d.returned {
				return
			}
			at = d.labelled
		}
	}
	d.pending, d.returned = false, q.Op == IRReturn
	if at.line <= 0 {
		return
	}
	if n := len(d.lines); n == 0 || d.lines[n-1].linePos != at || d.label {
		d.lines = append(d.lines, quadLine{i, at})
	}
	d.label = false
}

// insertQuads puts code in front of the quad with the number at, which has to
// be before the life of every local, and moves what counts the quads.
func (fn *IRFunc) insertQuads(at int, code ...Quad) {
	fn.Quads = slices.Insert(fn.Quads, at, code...)
	for i := range fn.Locals {
		if l := &fn.Locals[i]; l.Dies > 0 {
			l.Born, l.Dies = l.Born+len(code), l.Dies+len(code)
		}
	}
	if d := fn.Debug; d != nil {
		if d.entry >= at {
			d.entry += len(code)
		}
		d.body.each(func(b *debugBlock) {
			if b.from >= at {
				b.from += len(code)
			}
			if b.to >= at {
				b.to += len(code)
			}
		})
		for i := range d.lines {
			if d.lines[i].quad >= at {
				d.lines[i].quad += len(code)
			}
		}
	}
}

// codeFunc is a function in the code of a section, in which the places are in
// bytes. The code generator of the target says it (codeResult).
type codeFunc struct {
	fn         *IRFunc
	start, end int
	steps      frameSteps // funcframe.go
	lines      []codeLine // with -g, but none for a function of gaston's own
}

type codeLine struct {
	at int
	linePos
	body bool // where a debugger stops for the function: the prologue has ended
}

// originalName is the file that the debug information is of: for the output of
// a preprocessor, name.i, the one that its first line names.
func originalName(name string, src []byte) string {
	if strings.HasSuffix(name, ".i") {
		first, _, _ := strings.Cut(string(src), "\n")
		if at, ok := parseMarker(strings.TrimSuffix(first, "\r")); ok && at.file != "" {
			return at.file
		}
	}
	return name
}

// newUnitDebug is what the debug information of prog begins with, nil if none
// is asked for.
func newUnitDebug(prog *Node) *unitDebug {
	if !debugInfo {
		return nil
	}
	return &unitDebug{name: prog.Pos.file, dir: workingDir(), types: *prog.Debug}
}

// workingDir is the directory that the names of files are relative to.
func workingDir() string {
	dir, err := os.Getwd()
	if err != nil {
		return "."
	}
	return dir
}

// newFuncDebug is that of the definition n, nil for a function of gaston's own.
func (g *irGen) newFuncDebug(n *Node) *funcDebug {
	if g.prog.Debug == nil || g.ownSource {
		return nil
	}
	made := n.Name
	if name, ok := strings.CutSuffix(n.Name, inlineSuffix); ok && g.inlineOnly[name] != nil {
		n = g.inlineOnly[name] // what the local copy is of
	}
	body := &debugBlock{}
	return &funcDebug{name: writtenName(n.Name), made: made, decl: lineOf(n.Pos), end: lineOf(g.funcEnds[n].brace),
		typ: n.Fn, body: body, open: []*debugBlock{body}}
}

// startLines begins the lines of f, whose prologue has just been generated at
// byte offset at.
func (d *funcDebug) startLines(f *codeFunc, at int) {
	if d == nil {
		return
	}
	f.lines = append(f.lines, codeLine{at: f.start, linePos: d.decl})
	if d.entry == 0 {
		d.startBody(f, at)
	}
}

// startBody notes that a debugger stops at byte offset at for the function.
func (d *funcDebug) startBody(f *codeFunc, at int) {
	f.lines = append(f.lines, codeLine{at: at, linePos: d.decl, body: true})
}

// lineBefore notes the source line of quad i, whose code begins at byte offset
// at. Of two lines at one place the second stands: no code is of the first.
func (d *funcDebug) lineBefore(f *codeFunc, next *int, i, at int) {
	if i > 0 && i == d.entry {
		d.startBody(f, at)
	}
	lines := d.lines
	for ; *next < len(lines) && lines[*next].quad <= i; *next++ {
		pos := lines[*next].linePos
		if last := &f.lines[len(f.lines)-1]; last.at == at {
			last.linePos = pos
		} else {
			f.lines = append(f.lines, codeLine{at: at, linePos: pos})
		}
	}
}

// lineOfEnd puts the epilogue at byte offset at on the line of the closing
// brace, as gcc does: a debugger that stops there shows the variables at the
// end of the function. What the line of a return has no code for keeps its
// place.
func (d *funcDebug) lineOfEnd(f *codeFunc, at int) {
	if d == nil || d.end.line == 0 {
		return
	}
	if last := f.lines[len(f.lines)-1]; last.at != at && last.linePos != d.end {
		f.lines = append(f.lines, codeLine{at: at, linePos: d.end})
	}
}

// placeVars records where the variables of fn are in fr, given the byte offset
// of each quad, the end of the function, and base (the byte offset of the frame
// base relative to the start of fr: 0 on bottom-of-frame targets like arm64,
// -fr.frameSize on top-of-frame targets).
func (d *funcDebug) placeVars(fn *IRFunc, fr *frame, quadAt []int, end, base int) {
	if d == nil {
		return
	}
	at := func(quad int) int {
		if quad < len(quadAt) {
			return quadAt[quad]
		}
		return end
	}
	place := func(v *debugVar) {
		if off, ok := fr.offsets[v.made]; ok {
			v.off, v.placed = off+base, true
		}
	}
	for _, p := range d.params {
		place(p)
	}
	d.body.each(func(b *debugBlock) {
		b.start, b.end = at(b.from), at(b.to)
		for _, v := range b.vars {
			place(v) // one with static storage has no place here
		}
	})
	d.sizes = map[string]int{}
	for i := range fn.Locals {
		if name := fn.Locals[i].Name; strings.HasPrefix(name, sizeVarPrefix) {
			d.sizes[name] = fr.offsets[name] + base
		}
	}
	if off, ok := fr.offsets[nestChain]; ok {
		d.chain, d.chained = off+base, true
	}
}
