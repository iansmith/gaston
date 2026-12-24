package main

import (
	"errors"
	"math"
	"strconv"
	"strings"
)

// bigconst.go: integer constants that are too large.
//
// An integer constant that 64 bits do not hold has no type, and C makes that a
// constraint violation. GCC goes on with the low 64 bits of the value, typed as
// any other constant of that value, and says "integer constant is too large
// for its type": a warning, an error with -pedantic-errors. Programs have such
// constants, in tables that were generated for a wider machine and in code
// that is never run here, and they are compiled.
//
// A decimal constant without a "u" that fits unsigned long and not long is the
// other case: "integer constant is so large that it is unsigned". From C99 on
// such a constant has no type either, and the message is a pedwarn; in C90 it
// is an unsigned long by the rules, the message is a plain warning, and "this
// decimal constant is unsigned only in ISO C90" is added in the program (not
// in a #if). It is an unsigned long in gaston in every mode. GCC makes it an
// __int128 from C99 on, so "-9223372036854775808 < 0" holds there and not
// here: gaston has no 128-bit arithmetic.
//
// The preprocessor does the same in the condition of a #if, where an
// overflowed constant without "u" stays signed, whatever its base.

const (
	constantTooLarge  = "integer constant is too large for its type"
	constantUnsigned  = "integer constant is so large that it is unsigned"
	constantUnsigned0 = "this decimal constant is unsigned only in ISO C90"
)

// wrappedConstant returns the value of text, an integer constant without its
// suffix, modulo 2^64, and whether 64 bits hold the value.
func wrappedConstant(text string) (v uint64, fits bool) {
	digits, base := text, uint64(10)
	switch lower := strings.ToLower(text); {
	case strings.HasPrefix(lower, "0x"):
		digits, base = text[2:], 16
	case strings.HasPrefix(lower, "0b"):
		digits, base = text[2:], 2
	case strings.HasPrefix(text, "0"):
		base = 8
	}
	fits = true
	for i := 0; i < len(digits); i++ {
		d := uint64(hexDigitValue(digits[i]))
		fits = fits && holdsDigit(v, base, d)
		v = v*base + d
	}
	return v, fits
}

// holdsDigit reports whether 64 bits hold v with the digit d of the base after
// it.
func holdsDigit(v, base, d uint64) bool { return v <= (math.MaxUint64-d)/base }

// intValue returns the value of the integer constant text, which has no
// suffix; ok is false if it is no constant, which has been reported.
func (l *lexer) intValue(text string) (v uint64, ok bool) {
	v, err := strconv.ParseUint(text, 0, 64)
	switch {
	case err == nil:
	case errors.Is(err, strconv.ErrRange):
		v, _ = wrappedConstant(text)
		l.pedanticWhereUsed(constantTooLarge)
	default:
		l.Error("invalid integer literal: " + text)
		return 0, false
	}
	return v, true
}

// unsignedConstant reports that a decimal constant without "u" has become
// unsigned, a constant that 64 bits hold.
func (l *lexer) unsignedConstant() {
	if cStd.version >= "199901L" {
		l.pedanticWhereUsed(constantUnsigned)
		return
	}
	l.plainWarningWhereUsed(constantUnsigned)
	l.plainWarningWhereUsed(constantUnsigned0)
}

// plainWarningWhereUsed is pedanticWhereUsed for what is a warning with
// -pedantic-errors too.
func (l *lexer) plainWarningWhereUsed(msg string) {
	pos := l.srcPos
	if pos.call != nil {
		pos = pos.call.pos
	}
	defer func(at srcPos) { l.srcPos = at }(l.srcPos)
	l.srcPos = pos
	l.warn(msg)
}

// largeConstant is called by the evaluation of a #if with the value of an
// integer constant: fits says that 64 bits hold it, decimal and unsigned how
// it is written.
func (e *ifEval) largeConstant(v uint64, fits, decimal, unsigned bool) {
	switch {
	case !fits:
		e.gnu = append(e.gnu, constantTooLarge)
	case !decimal || unsigned || int64(v) >= 0:
	case cStd.version >= "199901L":
		e.gnu = append(e.gnu, constantUnsigned)
	default:
		e.warned = append(e.warned, constantUnsigned)
	}
}
