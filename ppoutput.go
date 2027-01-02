package main

import (
	"strconv"
	"strings"
)

// ppoutput.go: the text of -E, laid out as GCC's: line markers
// ("# 3 "file.c"", with 1 on entering a file, 2 on returning to one and 3 for a
// system header), or with -P none and no blank lines; with -C the comments.

// ppPending is something to write before the next token of -E: the marker of a
// file entered or left, or a comment.
type ppPending struct {
	comment string
	pos     srcPos
	flags   string // of a marker
}

// cppOutput writes the text of -E.
type cppOutput struct {
	out     strings.Builder
	at      srcPos // the line being written
	atStart bool   // nothing is on it yet
	bare    bool   // -P
}

func (w *cppOutput) newline() {
	w.out.WriteByte('\n')
	w.at.line++
	w.atStart = true
}

func (w *cppOutput) marker(pos srcPos, flags string) {
	if !w.atStart && w.out.Len() > 0 {
		w.out.WriteByte('\n')
	}
	w.out.WriteString("# " + strconv.Itoa(pos.line) + " " + strconv.Quote(markerFile(pos.file)) + flags + "\n")
	w.at, w.atStart = pos, true
}

// markerFile is the name of a file in a marker of -E. A header that is in
// gaston itself, <float.h> where no directory has the file, is no file that
// the reader could open: it has the name that GCC gives what it has built
// in, which the tools that take the markers for the files of a program know
// to leave out (Perl's makedepend makes its rules of them).
func markerFile(file string) string {
	if name, ok := strings.CutPrefix(file, "<"); ok {
		if name, ok = strings.CutSuffix(name, ">"); ok {
			if _, own := headerText(builtinHeaders, name); own {
				return "<built-in>"
			}
		}
	}
	return file
}

// moveTo starts the line of pos and reports whether it is a new one.
func (w *cppOutput) moveTo(pos srcPos) bool {
	if pos.call != nil {
		pos = pos.call.pos
	}
	pos.call = nil
	switch n := pos.line - w.at.line; {
	case pos.file == w.at.file && n == 0:
		return false
	case w.bare:
		if !w.atStart && w.out.Len() > 0 {
			w.out.WriteByte('\n')
		}
		w.at, w.atStart = pos, true
	case pos.file == w.at.file && n > 0 && n < 8:
		for range n {
			w.newline()
		}
	default:
		w.marker(pos, "")
	}
	return true
}

func (w *cppOutput) pending(items []ppPending) {
	for _, item := range items {
		if item.comment == "" {
			if !w.bare {
				w.marker(item.pos, item.flags)
			}
			continue
		}
		if !w.moveTo(item.pos) && !w.atStart {
			w.out.WriteByte(' ')
		}
		w.out.WriteString(item.comment)
		w.at.line += strings.Count(item.comment, "\n")
		w.atStart = false
	}
}

// pragma writes a pragma that is left to the compiler, on a line of its own.
// One that _Pragma made stands inside a line: GCC ends that line, or leaves it
// empty, says where it is in front of the pragma and again behind it, and goes
// on with the line.
func (w *cppOutput) pragma(t ppTok) {
	w.moveTo(t.pos)
	at := w.at
	if t.kind == ppPragmaOp {
		w.out.WriteByte('\n')
		w.atStart = true
		if !w.bare {
			w.marker(at, "")
		}
	}
	w.out.WriteString(t.text)
	w.newline()
	if t.kind == ppPragmaOp {
		if !w.bare {
			w.marker(at, "")
		}
		w.at, w.atStart = at, false
	}
}

// processCpp is process with the output of -E.
func (p *preprocessor) processCpp(src, file string) string {
	p.lines = 0
	p.cpp = true
	w := &cppOutput{atStart: true, bare: p.noMarkers}
	p.pushFile(src, file, file, noSearch)
	p.baseName = file
	if !w.bare {
		w.marker(srcPos{file: file, line: 1}, "")
	}
	var prev ppTok
	flush := func() {
		if len(p.pendingOut) > 0 {
			w.pending(p.pendingOut)
			p.pendingOut, prev = nil, ppTok{}
		}
	}
	for {
		t := p.next()
		flush()
		if t.kind == ppEOF {
			break
		}
		if t.kind == ppPragma || t.kind == ppPragmaOp {
			w.pragma(t)
			prev = ppTok{}
			continue
		}
		if w.moveTo(t.pos) {
			prev = ppTok{}
		}
		w.out.WriteString(t.ws)
		if t.ws == "" && needSpace(prev, t) {
			w.out.WriteByte(' ')
		}
		if plain, ok := digraphs[t.text]; ok {
			t.text = plain
		}
		w.out.WriteString(t.text)
		w.atStart = false
		prev = t
	}
	if !w.atStart {
		w.out.WriteByte('\n')
	}
	return w.out.String()
}
