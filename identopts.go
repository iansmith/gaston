package main

import (
	"fmt"
	"strings"
)

// identopts.go: what an identifier may have depends on the options.
//
// Universal character names and characters outside the basic set are C99's
// there: in the C90 modes GCC 13 does not take them, and "\" or the character
// is a "stray '\' in program". In a string or a character constant it takes
// \u00e9 in every mode, but in C90 it warns that
//
//	universal character names are only valid in C++ and C99
//
// "$" is a letter unless -fno-dollars-in-identifiers says otherwise. A GCC
// that is pedantic in a C90 mode reports the first "$ in identifier or
// number" of the file, and that one only, even if nothing is said of it
// because it is in a system header.

// noDollars is the option -fno-dollars-in-identifiers.
var noDollars bool

const (
	ucnNotC90 = "universal character names are only valid in C++ and C99"
	dollarC90 = "'$' in identifier or number"

	nullInLiteral = "null character(s) preserved in literal"
)

// extendedIdentifiers reports whether an identifier may have characters
// outside the basic set.
func extendedIdentifiers() bool { return cStd.version >= c99 }

// ucnInLiteral is called with every universal character name of a literal.
func (l *lexer) ucnInLiteral() {
	if extendedIdentifiers() {
		return
	}
	l.later(func(TypeKind) {
		defer func(at srcPos) { l.srcPos = at }(l.srcPos)
		if l.srcPos.call != nil {
			l.srcPos = l.srcPos.call.pos
		}
		if !inSystemHeader(l.srcPos.file, l.srcPos.line) {
			l.warn(ucnNotC90)
		}
	})
}

// skipping reports whether the lines read now are skipped. The text of a
// _Pragma is a file without conditions.
func (f *ppFile) skipping() bool {
	return len(f.conds) > 0 && !f.conds[len(f.conds)-1].active
}

// dollars is called with the tokens of every line that is not skipped.
func (p *preprocessor) dollars(f *ppFile, toks []ppTok) {
	if p.dollarSeen || extendedIdentifiers() || strings.HasPrefix(f.name, "<") || f.skipping() {
		return
	}
	for _, t := range toks {
		if (t.kind == ppIdent || t.kind == ppNumber) && strings.IndexByte(t.text, '$') >= 0 {
			p.dollarSeen = true
			p.extension(t.line, dollarC90)
			return
		}
	}
}

// nullsInLiterals is called with the tokens of every line that is not skipped.
// A null character behind a backslash is an unknown escape sequence.
func (p *preprocessor) nullsInLiterals(f *ppFile, toks []ppTok) {
	if f.skipping() {
		return
	}
	for _, t := range toks {
		if t.kind != ppString && t.kind != ppChar {
			continue
		}
		for i := 0; i < len(t.text); i++ {
			if t.text[i] == '\\' {
				i++
			} else if t.text[i] == 0 {
				p.warnAt(t.line, nullInLiteral)
				break
			}
		}
	}
}

// stray reports the character at the current position, whose first byte c has
// been consumed, if no token of C has it; it consumes the rest of it. GCC goes
// on as if it were not there. Of a null character it only warns.
func (l *lexer) stray(c byte) bool {
	switch {
	case c == 0:
		for l.pos < len(l.src) && l.src[l.pos] == 0 {
			l.pos++
		}
		l.warn("null character(s) ignored")
	case c >= 0x80 || c < ' ' || c == 0x7f:
		for l.pos < len(l.src) && l.src[l.pos]&0xc0 == 0x80 {
			l.pos++
		}
		l.Error(fmt.Sprintf(`stray '\%o' in program`, c))
	case strings.IndexByte("\\$@`#", c) >= 0:
		l.Error(fmt.Sprintf("stray '%c' in program", c))
	default:
		return false
	}
	return true
}
