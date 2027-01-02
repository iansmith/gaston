// asmscan.go — the source of the assembler: its lines, its statements, and the
// words in them.
package main

import (
	"cmp"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// asmError is an error at the byte offset pos of the text.
type asmError struct {
	pos int
	msg string
}

func (e *asmError) Error() string { return e.msg }

func asmErrorf(pos int, format string, args ...any) *asmError {
	return &asmError{pos, fmt.Sprintf(format, args...)}
}

// asmScanner reads one statement.
type asmScanner struct {
	mod      string
	modAt    int
	src      string // the text; what is left out of it, as comments, is blank
	pos      int
	asm      *assembler // for the names of symbols; without it there are none
	operator *string    // where the operator of a symbol goes, if one may be there
}

// forMacOS reports whether the text is read as an assembler for macOS reads
// it.
func (s *asmScanner) forMacOS() bool { return s.asm != nil && s.asm.mac != nil }

// ── sources and statements ──────────────────────────────────────────────────

// asmSource is a text that is being read: a file, or the expansion of a macro.
type asmSource struct {
	name   string
	text   string // without comments
	pos    int
	parent asmPos        // where it was included or called
	what   string        // for messages: "macro m", "" for a file
	marks  []asmLineMark // in the order of their places
	breaks []int         // where its lines end, once that is asked for
	macro  *asmExpansion // the call that this is the text of
	conds  int           // the .if that were open before
	// Of .rept and .irp: where in the text of parent the body is, and how many
	// lines it has here. lines is 0 for any other text.
	body, lines int
}

// asmLineMark says that the line at off is another line of a file, as the
// preprocessor and .line do.
type asmLineMark struct {
	off  int
	file string
	line int
}

// newAsmSource makes a source of the text of a file.
func newAsmSource(name, text string, format objectFormat) (*asmSource, *asmError) {
	src := &asmSource{name: name}
	var err *asmError
	src.text, src.marks, err = blankAsmComments(text, format == formatMachO)
	return src, err
}

// line returns the file and line of a position.
func (p asmPos) line() (string, int) {
	if p.src == nil {
		return "assembler", 0
	}
	src := p.src
	i := src.marksTo(p.off)
	if i == 0 {
		return src.name, 1 + src.linesTo(p.off)
	}
	m := src.marks[i-1]
	return cmp.Or(m.file, src.name), m.line + src.linesTo(p.off) - src.linesTo(m.off)
}

// linesTo is how many lines of the text end before off.
func (src *asmSource) linesTo(off int) int {
	if src.breaks == nil {
		src.breaks = []int{}
		for i := range len(src.text) {
			if src.text[i] == '\n' {
				src.breaks = append(src.breaks, i)
			}
		}
	}
	return sort.SearchInts(src.breaks, off)
}

// marksTo is how many marks are at off or before it.
func (src *asmSource) marksTo(off int) int {
	return sort.Search(len(src.marks), func(i int) bool { return src.marks[i].off > off })
}

// setLine says that the next line of the text is line n of file, for .line.
func (src *asmSource) setLine(file string, n int) {
	if src.pos <= len(src.text) && src.text[src.pos-1] == ';' {
		n = max(n-1, 0) // what follows is still on this one
	}
	src.marks = slices.Insert(src.marks, src.marksTo(src.pos), asmLineMark{off: src.pos, file: file, line: n})
}

// blankAsmComments replaces the comments of text by blanks, so that offsets
// stay what they are. What begins one is the target's (asmSyntax), but for a "#"
// at the start of a statement: one with a number and a name is the preprocessor's.
func blankAsmComments(text string, mac bool) (string, []asmLineMark, *asmError) {
	b := []byte(text)
	var marks []asmLineMark
	blank := func(from, to int) {
		for ; from < to; from++ {
			if b[from] != '\n' {
				b[from] = ' '
			}
		}
	}
	const atStart, anywhere = 1, 2
	begins := [256]byte{'#': atStart}
	for _, c := range []byte(tgt.syntax.statementComment) {
		begins[c] = atStart
	}
	for _, c := range []byte(tgt.syntax.comment) {
		begins[c] = anywhere
	}
	slashes := tgt.syntax.slashes
	lineStart := true
	for i := 0; i < len(b); i++ {
		c, next := b[i], byte(0)
		if i+1 < len(b) {
			next = b[i+1]
		}
		switch {
		case c == ';' && mac:
			// For macOS a semicolon begins a comment, and two percent signs
			// are what ends a statement in a line: here they become the
			// semicolon that the rest of the assembler knows.
			end := i
			for end < len(b) && b[end] != '\n' {
				end++
			}
			blank(i, end)
			i = end - 1
		case c == '%' && next == '%' && mac:
			b[i], b[i+1] = ';', ' '
			lineStart = true
			i++
		case c == '\n' || c == ';':
			lineStart = true
		case c == '/' && next == '*':
			n := strings.Index(text[i+2:], "*/")
			if n < 0 {
				return "", nil, asmErrorf(i, "unterminated comment")
			}
			blank(i, i+n+4)
			i += n + 3
		case slashes && c == '/' && next == '/', begins[c] == atStart && lineStart, begins[c] == anywhere:
			end := i
			for end < len(b) && b[end] != '\n' {
				end++
			}
			if c == '#' && lineStart {
				if m, rest, ok := asmLineMarker(string(b[i:end])); ok {
					m.off = min(end+1, len(b))
					marks = append(marks, m)
					// What follows a semicolon is not of the comment.
					if j := strings.IndexByte(rest, ';'); j >= 0 {
						end -= len(rest) - j
					}
				}
			}
			blank(i, end)
			i = end - 1
		case c == '"' || c == '\'':
			lineStart = false
			i = skipAsmQuoted(text, i) - 1
		case !isAsmBlank(c):
			lineStart = false
		}
	}
	return string(b), marks, nil
}

// asmLineMarker reads # 12 "file.S" 1 2 and returns what follows the name.
func asmLineMarker(line string) (m asmLineMark, after string, ok bool) {
	fields := strings.SplitN(strings.TrimSpace(line[1:]), " ", 2)
	n, err := strconv.Atoi(fields[0])
	if err != nil || n < 0 || len(fields) < 2 {
		return m, "", false
	}
	rest := strings.TrimSpace(fields[1])
	if !strings.HasPrefix(rest, "\"") {
		return m, "", false
	}
	name, err := strconv.QuotedPrefix(rest)
	if err != nil {
		return m, "", false
	}
	m.file, _ = strconv.Unquote(name)
	m.line = n
	return m, rest[len(name):], true
}

// skipAsmQuoted returns the end of the string or the character that begins at i.
// The closing quote of a character is not needed.
func skipAsmQuoted(s string, i int) int {
	if s[i] == '\'' {
		i++
		if i+1 < len(s) && s[i] == '\\' {
			i++
		}
		if i < len(s) && s[i] != '\n' {
			if i++; i < len(s) && s[i] == '\'' {
				i++
			}
		}
		return i
	}
	for i++; i < len(s) && s[i] != '"'; i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
		}
	}
	return min(i+1, len(s))
}

// next returns the next statement of the source that is not blank: the text
// from its first character on, and where that is.
func (src *asmSource) next() (stmt string, at int, ok bool) {
	for src.pos < len(src.text) {
		start := src.pos
		for start < len(src.text) && isAsmBlank(src.text[start]) {
			start++
		}
		end := start
		for end < len(src.text) && src.text[end] != '\n' && src.text[end] != ';' {
			if c := src.text[end]; c == '"' || c == '\'' {
				end = skipAsmQuoted(src.text, end)
			} else {
				end++
			}
		}
		src.pos = end + 1
		if stmt = strings.TrimRight(src.text[start:end], " \t\r\f\v"); stmt != "" {
			return stmt, start, true
		}
	}
	return "", len(src.text), false
}

func isAsmBlank(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\v' || c == '\f' }

func isAsmWord(c byte) bool {
	return c == '_' || c == '.' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

func (s *asmScanner) skip() {
	for s.pos < len(s.src) && isAsmBlank(s.src[s.pos]) {
		s.pos++
	}
}

// peek returns the next character that is not blank, 0 at the end.
func (s *asmScanner) peek() byte {
	if s.skip(); s.pos == len(s.src) {
		return 0
	}
	return s.src[s.pos]
}

func (s *asmScanner) accept(c byte) bool {
	if s.peek() != c {
		return false
	}
	s.pos++
	return true
}

// rawWord reads a word, "" if none follows.
func (s *asmScanner) rawWord() string {
	s.skip()
	start := s.pos
	for s.pos < len(s.src) && isAsmWord(s.src[s.pos]) {
		s.pos++
	}
	return s.src[start:s.pos]
}

// word reads a word in lower case.
func (s *asmScanner) word() string { return strings.ToLower(s.rawWord()) }

// symbolName reads the name of a symbol, which may be in quotes.
func (s *asmScanner) symbolName() (string, *asmError) {
	at := s.pos
	if s.peek() == '"' {
		name, err := s.quoted()
		if err == nil && name == "" {
			err = asmErrorf(at, "a name is missing")
		}
		return name, err
	}
	name := s.rawWord()
	if name == "" || name[0] >= '0' && name[0] <= '9' {
		s.pos = at
		return "", asmErrorf(at, "a name is expected")
	}
	return name, nil
}

// quoted reads a string.
func (s *asmScanner) quoted() (string, *asmError) {
	at := s.pos
	if !s.accept('"') {
		return "", asmErrorf(at, "a string is expected")
	}
	var out []byte
	for s.pos < len(s.src) {
		c := s.src[s.pos]
		s.pos++
		switch {
		case c == '"':
			return string(out), nil
		case c == '\\' && s.pos < len(s.src):
			c = s.escape()
		}
		out = append(out, c)
	}
	return "", asmErrorf(at, "unterminated string")
}

// unexpected is the error that what follows does not belong here.
func (s *asmScanner) unexpected() *asmError {
	if c := s.peek(); c != 0 {
		return asmErrorf(s.pos, "unexpected '%c'", c)
	}
	return asmErrorf(s.pos, "an operand is missing")
}

// end is the error that something follows what should be the end.
func (s *asmScanner) end() *asmError {
	if s.peek() != 0 {
		return s.unexpected()
	}
	return nil
}
