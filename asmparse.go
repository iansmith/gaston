package main

import (
	"fmt"
	"strings"
)

// asmparse.go — AArch64 assembler text. parseAsmText splits text into
// instructions, each a mnemonic and its operands, as the GNU assembler reads
// them. What instructions there are and what operands each takes is not known
// here (asmtable.go), nor where the text comes from (asmstmt.go).

// asmError is an error at the byte offset pos of the text.
type asmError struct {
	pos int
	msg string
}

func (e *asmError) Error() string { return e.msg }

func asmErrorf(pos int, format string, args ...any) *asmError {
	return &asmError{pos, fmt.Sprintf(format, args...)}
}

// asmInst is one instruction. Names and registers are in lower case.
type asmInst struct {
	pos  int // of the mnemonic
	name string
	ops  []asmOpnd
}

type asmOpndKind int

const (
	opndReg   asmOpndKind = iota // x0, w0, sp, wsp, xzr, wzr
	opndImm                      // #n or n
	opndMem                      // [base], [base, #n], [base, index, ext #n], with "!"
	opndShift                    // lsl #n, uxtw, sxtw #n
	opndName                     // any other word: eq, ish, cntvct_el0, v0.4s
)

type asmOpnd struct {
	pos  int
	kind asmOpndKind

	reg  int  // opndReg, and the base of opndMem: 0 to 31
	wide bool // opndReg: 64 bits
	sp   bool // opndReg, base of opndMem: number 31 is the stack pointer, not zero

	imm    int64  // opndImm, the offset of opndMem, the amount of opndShift
	hasImm bool   // opndMem, opndShift: the amount is written
	name   string // opndShift, opndName

	index *asmOpnd // opndMem: the index register
	ext   *asmOpnd // opndMem: its shift
	pre   bool     // opndMem: "!"
}

// asmScanner reads one statement.
type asmScanner struct {
	src string // the text; what is left out of it, as comments, is blank
	pos int
}

// blankAsmComments replaces the comments of text by blanks, so that offsets
// stay what they are. "#" begins a comment at the start of a line only.
func blankAsmComments(text string) (string, *asmError) {
	b := []byte(text)
	blank := func(from, to int) {
		for ; from < to; from++ {
			if b[from] != '\n' {
				b[from] = ' '
			}
		}
	}
	lineStart := true
	for i := 0; i < len(b); i++ {
		switch {
		case b[i] == '\n':
			lineStart = true
			continue
		case strings.HasPrefix(string(b[i:min(i+2, len(b))]), "//"), b[i] == '#' && lineStart:
			end := i
			for end < len(b) && b[end] != '\n' {
				end++
			}
			blank(i, end)
			i = end - 1
		case strings.HasPrefix(string(b[i:min(i+2, len(b))]), "/*"):
			n := strings.Index(string(b[i+2:]), "*/")
			if n < 0 {
				return "", asmErrorf(i, "unterminated comment")
			}
			blank(i, i+n+4)
			i += n + 3
		case b[i] != ' ' && b[i] != '\t' && b[i] != '\r':
			lineStart = false
		}
	}
	return string(b), nil
}

// asmStatement is the text of one statement of src, from pos to end.
type asmStatement struct{ pos, end int }

// splitAsm returns the comment-free text and its statements that are not blank.
func splitAsm(text string) (string, []asmStatement, *asmError) {
	src, err := blankAsmComments(text)
	if err != nil {
		return "", nil, err
	}
	var out []asmStatement
	for pos := 0; pos <= len(src); {
		end := len(src)
		if n := strings.IndexAny(src[pos:], ";\n"); n >= 0 {
			end = pos + n
		}
		if strings.TrimSpace(src[pos:end]) != "" {
			start := pos
			for isAsmBlank(src[start]) {
				start++
			}
			out = append(out, asmStatement{start, end})
		}
		pos = end + 1
	}
	return src, out, nil
}

func isAsmBlank(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\v' || c == '\f' }

func isAsmWord(c byte) bool {
	return c == '_' || c == '.' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// parseAsmText parses text.
func parseAsmText(text string) ([]asmInst, *asmError) {
	src, stmts, err := splitAsm(text)
	if err != nil {
		return nil, err
	}
	var out []asmInst
	for _, st := range stmts {
		s := &asmScanner{src: src[:st.end], pos: st.pos}
		inst, err := s.instruction()
		if err != nil {
			return nil, err
		}
		out = append(out, inst)
	}
	return out, nil
}

// asmMnemonics returns the instructions of a text whose operands need not be
// readable yet, without the operands.
func asmMnemonics(text string) ([]asmInst, *asmError) {
	src, stmts, err := splitAsm(text)
	if err != nil {
		return nil, err
	}
	var out []asmInst
	for _, st := range stmts {
		s := &asmScanner{src: src[:st.end], pos: st.pos}
		name, err := s.mnemonic()
		if err != nil {
			return nil, err
		}
		out = append(out, asmInst{pos: st.pos, name: name})
	}
	return out, nil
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

// word reads a word in lower case, "" if none follows.
func (s *asmScanner) word() string {
	s.skip()
	start := s.pos
	for s.pos < len(s.src) && isAsmWord(s.src[s.pos]) {
		s.pos++
	}
	return strings.ToLower(s.src[start:s.pos])
}

// unexpected is the error that what follows does not belong here.
func (s *asmScanner) unexpected() *asmError {
	if c := s.peek(); c != 0 {
		return asmErrorf(s.pos, "unexpected '%c'", c)
	}
	return asmErrorf(s.pos, "an operand is missing")
}

// mnemonic reads the name of the instruction that begins the statement.
func (s *asmScanner) mnemonic() (string, *asmError) {
	start := s.pos
	name := s.word()
	switch {
	case name == "":
		return "", s.unexpected()
	case s.peek() == ':':
		return "", asmErrorf(start, "label '%s'", s.src[start:start+len(name)])
	case name[0] == '.':
		return "", asmErrorf(start, "directive '%s'", name)
	case start+len(name) < len(s.src) && !isAsmBlank(s.src[start+len(name)]):
		s.pos = start + len(name)
		return "", s.unexpected()
	}
	return name, nil
}

func (s *asmScanner) instruction() (asmInst, *asmError) {
	inst := asmInst{pos: s.pos}
	var err *asmError
	if inst.name, err = s.mnemonic(); err != nil {
		return inst, err
	}
	if s.peek() == 0 {
		return inst, nil
	}
	for {
		op, err := s.operand()
		if err != nil {
			return inst, err
		}
		inst.ops = append(inst.ops, op)
		if s.peek() == 0 {
			return inst, nil
		}
		if !s.accept(',') {
			return inst, s.unexpected()
		}
	}
}

func (s *asmScanner) operand() (asmOpnd, *asmError) {
	c := s.peek()
	op := asmOpnd{pos: s.pos}
	switch {
	case c == '[':
		return s.memory()
	case c == '#' || c == '(' || c == '-' || c == '+' || c == '~' || c >= '0' && c <= '9':
		op.kind = opndImm
		var err *asmError
		op.imm, err = s.immediate()
		return op, err
	case !isAsmWord(c):
		return op, s.unexpected()
	}
	word := s.word()
	if reg, ok := asmRegister(word); ok {
		reg.pos = op.pos
		return reg, nil
	}
	if !asmShifts[word] {
		op.kind, op.name = opndName, word
		return op, nil
	}
	op.kind, op.name = opndShift, word
	if c := s.peek(); c != 0 && c != ',' && c != ']' {
		var err *asmError
		op.hasImm = true
		op.imm, err = s.immediate()
		return op, err
	}
	return op, nil
}

// memory reads an operand in brackets.
func (s *asmScanner) memory() (asmOpnd, *asmError) {
	op := asmOpnd{pos: s.pos, kind: opndMem}
	s.pos++
	at := s.pos
	base, ok := asmRegister(s.word())
	if !ok || !base.wide {
		return op, asmErrorf(at, "the base of an address is a 64-bit register")
	}
	op.reg, op.sp = base.reg, base.sp
	if s.accept(',') {
		next, err := s.operand()
		switch {
		case err != nil:
			return op, err
		case next.kind == opndImm:
			op.imm, op.hasImm = next.imm, true
		case next.kind == opndReg:
			op.index = &next
			if s.accept(',') {
				ext, err := s.operand()
				if err != nil {
					return op, err
				}
				if ext.kind != opndShift {
					return op, asmErrorf(ext.pos, "a shift or an extension is expected")
				}
				op.ext = &ext
			}
		default:
			return op, asmErrorf(next.pos, "an offset or an index register is expected")
		}
	}
	if !s.accept(']') {
		return op, s.unexpected()
	}
	op.pre = s.accept('!')
	return op, nil
}

// asmShifts are the words that shift or extend a register operand.
var asmShifts = map[string]bool{
	"lsl": true, "lsr": true, "asr": true, "ror": true,
	"uxtb": true, "uxth": true, "uxtw": true, "uxtx": true,
	"sxtb": true, "sxth": true, "sxtw": true, "sxtx": true,
}

// asmRegister returns the general register that name denotes.
func asmRegister(name string) (asmOpnd, bool) {
	op := asmOpnd{kind: opndReg, wide: true}
	switch name {
	case "sp":
		op.reg, op.sp = 31, true
	case "wsp":
		op.reg, op.sp, op.wide = 31, true, false
	case "xzr":
		op.reg = 31
	case "wzr":
		op.reg, op.wide = 31, false
	case "lr":
		op.reg = 30
	case "fp":
		op.reg = 29
	case "ip0":
		op.reg = 16
	case "ip1":
		op.reg = 17
	default:
		if len(name) < 2 || len(name) > 3 || name[0] != 'x' && name[0] != 'w' || name[1] == '0' && len(name) == 3 {
			return op, false
		}
		for _, c := range name[1:] {
			if c < '0' || c > '9' {
				return op, false
			}
			op.reg = op.reg*10 + int(c-'0')
		}
		op.wide = name[0] == 'x'
		return op, op.reg <= 30
	}
	return op, true
}

// immediate reads an integer expression, with or without "#".
func (s *asmScanner) immediate() (int64, *asmError) {
	s.accept('#')
	return s.binary(1)
}

// asmPrec are the binary operators and their precedence, which is not that of C.
var asmPrec = map[string]int{
	"+": 1, "-": 1,
	"|": 2, "&": 2, "^": 2,
	"*": 3, "/": 3, "%": 3, "<<": 3, ">>": 3,
}

func (s *asmScanner) binary(prec int) (int64, *asmError) {
	v, err := s.unary()
	for err == nil {
		s.skip()
		rest := s.src[s.pos:]
		op := rest[:min(1, len(rest))]
		if len(rest) > 1 && (rest[:2] == "<<" || rest[:2] == ">>") {
			op = rest[:2]
		}
		p := asmPrec[op]
		if p == 0 || p < prec {
			break
		}
		at := s.pos
		s.pos += len(op)
		var w int64
		if w, err = s.binary(p + 1); err != nil {
			break
		}
		switch op {
		case "+":
			v += w
		case "-":
			v -= w
		case "|":
			v |= w
		case "&":
			v &= w
		case "^":
			v ^= w
		case "*":
			v *= w
		case "<<", ">>":
			if w < 0 || w > 63 {
				return 0, asmErrorf(at, "shift by %d", w)
			}
			if op == "<<" {
				v <<= w
			} else {
				v = int64(uint64(v) >> w)
			}
		default:
			if w == 0 {
				return 0, asmErrorf(at, "division by zero")
			}
			if op == "/" {
				v /= w
			} else {
				v %= w
			}
		}
	}
	return v, err
}

func (s *asmScanner) unary() (int64, *asmError) {
	switch c := s.peek(); {
	case c == '-' || c == '+' || c == '~':
		s.pos++
		v, err := s.unary()
		switch c {
		case '-':
			v = -v
		case '~':
			v = ^v
		}
		return v, err
	case c == '(':
		s.pos++
		v, err := s.binary(1)
		if err == nil && !s.accept(')') {
			err = s.unexpected()
		}
		return v, err
	case c >= '0' && c <= '9':
		at := s.pos
		word := s.word()
		v, ok := asmNumber(word)
		if !ok {
			return 0, asmErrorf(at, "'%s' is not a number", word)
		}
		return v, nil
	case isAsmWord(c):
		at := s.pos
		return 0, asmErrorf(at, "'%s' is not a number", s.word())
	}
	return 0, s.unexpected()
}

// asmNumber returns the value of a number, modulo 2^64.
func asmNumber(word string) (int64, bool) {
	base, digits := uint64(10), word
	switch {
	case strings.HasPrefix(word, "0x"):
		base, digits = 16, word[2:]
	case strings.HasPrefix(word, "0b"):
		base, digits = 2, word[2:]
	case len(word) > 1 && word[0] == '0':
		base, digits = 8, word[1:]
	}
	var v uint64
	for _, c := range digits {
		d := uint64(strings.IndexRune("0123456789abcdef", c))
		if d >= base || v > (1<<64-1-d)/base { // -1 for no digit is large
			return 0, false
		}
		v = v*base + d
	}
	return int64(v), digits != ""
}
