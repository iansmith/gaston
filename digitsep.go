package main

import "strings"

// digitsep.go: the digit separators of C2X, 1'000'000. A preprocessing number
// has them in every place; that they are between two digits is a constraint
// on a constant that is evaluated, by the compiler or in #if. The messages are
// GCC 13's.

// separates returns the length of the separators at s[i:] that belong to the
// preprocessing number in front of them, 0 if there are none.
func separates(s string, i int) int {
	if cStd.version < c2x {
		return 0
	}
	n := 0
	for i+n < len(s) && s[i+n] == '\'' {
		n++
	}
	if n == 0 || i+n == len(s) || !isLetter(s[i+n]) && !isDigit(s[i+n]) {
		return 0
	}
	return n
}

// ppNumberEnd returns the end of the preprocessing number that begins at
// s[i:].
func ppNumberEnd(s string, i int) int {
	for j := i + 1; ; {
		if j == len(s) {
			return j
		}
		n := identCharLen(s, j) + separates(s, j)
		if (s[j] == '+' || s[j] == '-') && strings.IndexByte("eEpP", s[j-1]) >= 0 || s[j] == '.' {
			n = 1
		}
		if n == 0 {
			return j
		}
		j += n
	}
}

// joinDigits returns the number without its separators, and what GCC says if
// one of them has no digits around it.
func joinDigits(number string) (joined, msg string) {
	if strings.IndexByte(number, '\'') < 0 {
		return number, ""
	}
	digit, exponent, base := isDigit, "eE", 0
	if strings.HasPrefix(strings.ToLower(number), "0x") {
		digit, exponent, base = isHexDigit, "pP", 2
	} else if strings.HasPrefix(strings.ToLower(number), "0b") {
		base = 2
	}
	var out strings.Builder
	for i := 0; i < len(number); i++ {
		if number[i] != '\'' {
			out.WriteByte(number[i])
			if strings.IndexByte(exponent, number[i]) >= 0 {
				digit = isDigit // also in a hexadecimal constant
			}
			continue
		}
		before, after := number[i-1], number[i+1]
		in := func(set string) bool {
			return strings.IndexByte(set, before) >= 0 || strings.IndexByte(set, after) >= 0
		}
		switch {
		case msg != "":
		case after == '\'':
			msg = "adjacent digit separators"
		case i == base && base > 0:
			msg = "digit separator after base indicator"
		case in("."):
			msg = "digit separator adjacent to decimal point"
		case in(exponent + "+-"):
			msg = "digit separator adjacent to exponent"
		case !digit(before) || !digit(after):
			msg = "digit separator outside digit sequence"
		}
	}
	return out.String(), msg
}

// separatedNumber scans the number at the current position, if there is one
// and it has digit separators, as if it had none.
func (l *lexer) separatedNumber(lval *yySymType) (tok int, ok bool) {
	c := l.src[l.pos]
	if cStd.version < c2x || !isDigit(c) && (c != '.' || l.pos+1 == len(l.src) || !isDigit(l.src[l.pos+1])) {
		return 0, false
	}
	end := ppNumberEnd(l.src, l.pos)
	joined, msg := joinDigits(l.src[l.pos:end])
	if len(joined) == end-l.pos {
		return 0, false
	}
	if msg != "" {
		l.Error(msg)
	}
	src := l.src
	l.src, l.pos = joined, 0
	tok = l.lex(lval)
	rest := len(joined) - l.pos
	l.src, l.pos = src, end-rest
	return tok, true
}
