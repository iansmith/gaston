package main

import (
	"fmt"
	"strings"
)

// numsuffix.go: a constant is a whole preprocessing number (C11 6.4.8): the
// digits, and every letter, digit, underscore and period that follows them,
// with a sign after "e" or "p". What the lexer does not know as a suffix is
// not the next token, "12abc" is not 12 and abc: GCC 13 says
//
//	invalid suffix "abc" on integer constant
//	invalid suffix "fl" on floating constant
//	too many decimal points in number         1.2.3
//	invalid digit "9" in octal constant       019
//	exponent has no digits                    1e+
//	hexadecimal floating constants require an exponent
//	no digits in hexadecimal floating constant
//
// and so "0x1e+1" is an error, a hexadecimal constant with the suffix "+1",
// and no sum. The preprocessor has the same rule and puts a space between two
// tokens that would read as one.

// gnuFloatSuffixes are the suffixes of floating constants that GCC 13 takes
// and gaston does not, but for typeFacts.suffixes: of _FloatN and _FloatNx, of __float128 and
// of the decimal types.
var gnuFloatSuffixes = map[string]bool{
	"f32": true, "f64": true, "f128": true, "f32x": true, "f64x": true,
	"q": true, "df": true, "dd": true, "dl": true,
}

// otherFloatSuffixes are those that GCC knows and has for some targets only.
var otherFloatSuffixes = map[string]bool{"w": true, "f128x": true}

// hexPrefix reports whether the number s begins as a hexadecimal constant
// does: "0x" alone is a zero with the suffix "x".
func hexPrefix(s string) bool {
	return len(s) > 2 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X') && (isHexDigit(s[2]) || s[2] == '.')
}

// wrongNumber is called when the lexer has read a constant: its digits are
// src[start:end] and the suffixes that it knows end where the lexer is; kind
// is "integer" or "floating". It returns 0 if GCC takes the constant so far.
// Otherwise it reports what GCC rejects in it, skips the rest of the number
// and returns the token of a zero, so that the parser goes on.
func (l *lexer) wrongNumber(lval *yySymType, start, end int, kind string) int {
	digits := l.src[start:end]
	stop := start + numberLength(l.src[start:])
	hex := hexPrefix(digits)
	switch last := digits[len(digits)-1]; {
	case kind == "floating" && hex && strings.Trim(digits[2:strings.IndexAny(digits+"p", "pP")], ".") == "":
		l.Error("no digits in hexadecimal floating constant")
	case kind == "floating" && (last == '+' || last == '-' || !hex && (last == 'e' || last == 'E') || hex && (last == 'p' || last == 'P')):
		l.Error("exponent has no digits")
	case kind == "floating" && hex && !strings.ContainsAny(digits, "pP"):
		l.Error("hexadecimal floating constants require an exponent")
	case stop > l.pos && l.src[end] == '.':
		l.Error("too many decimal points in number")
	case stop > l.pos && kind == "floating" && gnuFloatSuffixes[strings.ToLower(l.src[end:stop])]:
		l.Error(fmt.Sprintf("the suffix \"%s\" on a floating constant, which GCC has, is not supported", l.src[end:stop]))
	case stop > l.pos && kind == "floating" && otherFloatSuffixes[strings.ToLower(l.src[end:stop])]:
		l.Error("unsupported non-standard suffix on floating constant")
	case stop > l.pos:
		l.Error(fmt.Sprintf("invalid suffix \"%s\" on %s constant", l.src[end:stop], kind))
	case kind == "integer" && len(digits) > 1 && digits[0] == '0' && isDigit(digits[1]) && strings.ContainsAny(digits, "89"):
		largest := '8'
		if strings.IndexByte(digits, '9') >= 0 {
			largest = '9'
		}
		l.Error(fmt.Sprintf("invalid digit \"%c\" in octal constant", largest))
	default:
		return 0
	}
	l.pos = max(l.pos, stop)
	lval.ival, lval.fval, lval.kind, lval.flag = 0, quad{}, TypeInt, false
	return NUM
}
