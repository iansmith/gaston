package main

import (
	"fmt"
	"strings"
)

// oldpp.go: what gcc's preprocessor says about the directives of old programs
// and gaston's said nothing about. Each is gcc 13's warning, an error with
// -pedantic-errors, unless noted; warnopts.go and pedwarn.go decide.

// pedwarnAt reports what gcc makes a warning, and an error with
// -pedantic-errors, about a line of the file being read. Like a warning it is
// not given in a system header.
func (p *preprocessor) pedwarnAt(line int, format string, args ...any) {
	system := systemHeaders[p.files[len(p.files)-1].name]
	if !system && pedanticErrors && warnOpts.pedanticError(warningClass(fmt.Sprintf(format, args...))) {
		p.errorAt(line, format, args...)
	} else {
		p.warnAt(line, format, args...)
	}
}

// afterHeader reports whether something follows the name of the header in the
// tokens toks of #include. rest is their spelling after the name, in which the
// macros are expanded unless the name itself is a token; gcc expands what
// follows it too.
func (p *preprocessor) afterHeader(toks []ppTok, rest string) bool {
	if len(toks) > 0 && toks[0].kind == ppHeader {
		return len(p.expandList(toks[1:])) > 0
	}
	return strings.TrimSpace(rest) != ""
}

// extraTokens reports, if extra, that tokens follow what the directive dir
// takes: "#ifdef DEBUG || TEST", "#undef A B", "#include <a.h> b". gcc ignores
// them after a warning. After #else and #endif see endifLabel; after #if they
// are part of an expression that is wrong.
func (p *preprocessor) extraTokens(dir string, extra bool, line int) {
	if extra {
		p.pedwarnAt(line, "extra tokens at end of #%s directive", dir)
	}
}
