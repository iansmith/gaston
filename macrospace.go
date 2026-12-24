package main

import "strings"

// macrospace.go: "#define A+1", with nothing between the name of a macro and
// its replacement list. C99 requires white space there, and GCC 13 says so by
// default, a pedwarn. C90 allows the characters of the basic set, which GCC
// only warns of; for another one, "@" and "$" in effect, it is a pedwarn too.

const (
	macroSpaceC99 = "ISO C99 requires whitespace after the macro name"
	macroSpaceC90 = "missing whitespace after the macro name"
)

// macroSpace is called with the replacement list of a macro without
// parameters.
func (p *preprocessor) macroSpace(toks []ppTok, line int) {
	switch {
	case len(toks) == 0 || toks[0].ws != "":
	case cStd.version >= c99:
		p.pedwarnAt(line, macroSpaceC99)
	case toks[0].kind == ppOther && strings.IndexByte("!\"#%&'()*+,-./:;<=>?[\\]^{|}~", toks[0].text[0]) < 0:
		p.pedwarnAt(line, macroSpaceC90)
	default:
		p.warnAt(line, macroSpaceC90)
	}
}
