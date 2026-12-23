package main

import "strings"

// complex.go: _Complex is not supported, and __STDC_NO_COMPLEX__ says so. Every
// complex type, operator and constant in the program is an error: without
// _Complex the declaration would have the real type, which has another size and
// is passed in another way.

var complexWords = map[string]bool{
	"_Complex": true, "__complex": true, "__complex__": true, "_Imaginary": true,
	"__real": true, "__real__": true, "__imag": true, "__imag__": true,
}

// rejectComplex reports what, once for a file: <complex.h> has a hundred uses.
func (l *lexer) rejectComplex(what string) {
	if !l.sawComplex {
		l.sawComplex = true
		l.Error(what + " is not supported")
	}
}

// imaginarySuffix rejects the suffix of an imaginary constant (a GNU
// extension) at the current position, before or after the other suffixes.
func (l *lexer) imaginarySuffix() {
	if l.pos < len(l.src) && strings.IndexByte("iIjJ", l.src[l.pos]) >= 0 {
		l.pos++
		l.rejectComplex("_Complex (an imaginary constant)")
	}
}
