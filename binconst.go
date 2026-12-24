package main

import (
	"fmt"
	"os"
	"strings"
)

// binconst.go: the binary constants of GNU C and C23, 0b101. GCC 13 takes
// them under every standard; before C23 its preprocessor has a word on each
// when it is pedantic, where the constant is written: in the replacement list
// of a macro for one that a macro makes, and not at all in a system header.
// A constant that only becomes part of a string is none.

// binaryPrefix reports whether the number s begins as a binary constant
// does: "0b1" does, "0b2" is a zero with a suffix.
func binaryPrefix(s string) bool {
	return len(s) > 2 && s[0] == '0' && (s[1] == 'b' || s[1] == 'B') && (s[2] == '0' || s[2] == '1')
}

// binaryDigits returns the length of the prefix and the digits of the binary
// constant at the start of s, and what GCC rejects in it, if anything: a digit
// that is not binary, of which it names the largest, or what makes a number a
// floating one.
func binaryDigits(s string) (n int, wrong string) {
	largest, floating := byte('0'), false
	i := 2
scan:
	for ; i < len(s); i++ {
		switch c := s[i]; {
		case isDigit(c):
			largest = max(largest, c)
		case c == '.' && !floating:
			floating = true
		case c == 'e' || c == 'E':
			floating = true
			break scan
		default:
			break scan
		}
		if !floating {
			n = i + 1
		}
	}
	switch {
	case largest > '1':
		return n, fmt.Sprintf("invalid digit \"%c\" in binary constant", largest)
	case floating:
		return n, `invalid prefix "0b" for floating constant`
	}
	return n, ""
}

// numberLength returns the length of the preprocessing number at the start
// of s (C11 6.4.8).
func numberLength(s string) int {
	i := 0
	for ; i < len(s); i++ {
		switch c := s[i]; {
		case isLetter(c) || isDigit(c) || c == '.':
		case (c == '+' || c == '-') && i > 0 && strings.IndexByte("eEpP", s[i-1]) >= 0:
		default:
			return i
		}
	}
	return i
}

// binaryConstant scans the binary constant that the lexer is at, if it is at
// one. A wrong one is a zero after the error.
func (l *lexer) binaryConstant(lval *yySymType) (tok int, ok bool) {
	rest := l.src[l.pos:]
	if !binaryPrefix(rest) {
		return 0, false
	}
	n, wrong := binaryDigits(rest)
	if wrong != "" {
		l.Error(wrong)
		l.pos += numberLength(rest)
		lval.ival, lval.kind, lval.flag = 0, TypeInt, false
		return NUM, true
	}
	start, errors, at := l.pos, l.errors, l.srcPos
	l.pos += n
	tok = l.intLiteral(lval, start, l.pos)
	if l.errors == errors {
		l.gnuC(at, binaryConstant) // GCC has checked the suffix by now
	}
	return tok, true
}

// binaryConstant is called with every number t of the expression of a #if,
// evaluated or not, and its value v, which it returns. It notes a binary
// constant that GCC has a word on; a wrong one has had its error.
func (e *ifEval) binaryConstant(t ppTok, v ifValue) ifValue {
	if binaryPrefix(t.text) && e.err == nil && cStd.version < gnuForms[binaryConstant].until && warnOpts.enabled("pedantic") {
		e.base2 = append(e.base2, t.pos)
	}
	return v
}

// binaryConstants reports the binary constants of a #if on a line of the file
// being read: at holds where each is written, which is the zero value for one
// that no file has (the value of a macro of the command line).
func (p *preprocessor) binaryConstants(at []srcPos, line int) {
	msg := gnuForms[binaryConstant].says
	class := p.classOf(msg)
	for _, pos := range at {
		if pos.line == 0 {
			pos = srcPos{file: p.files[len(p.files)-1].name, line: line}
		}
		switch {
		case inSystemHeader(pos.file, pos.line), strings.HasPrefix(pos.file, "<"):
		case pedanticErrors && warnOpts.pedanticError(class):
			p.errorf(pos.file, pos.line, "%s%s", msg, pos.usedIn())
		default:
			text, isError := warnOpts.diagnostic(class, pos.file, pos.prefix(), msg, pos.usedIn())
			if text != "" {
				fmt.Fprintln(os.Stderr, text)
			}
			if isError {
				p.errors++
			}
		}
	}
}
