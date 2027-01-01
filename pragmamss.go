// pragmamss.go — #pragma ms_struct, which asks for the Microsoft layout of
// bit-fields (layout.go). clang has it for arm64 macOS; gcc for AArch64 Linux
// ignores it, and so does gaston for the Linux target.
//
// The forms are clang's: on, off and reset. reset is off, which is the default.
// Whatever clang ignores with a warning is ignored with that warning here.
//
// The preprocessor hands the parser only what results: "#pragma ms_struct(on)"
// or "#pragma ms_struct(off)" in its output, at the place of the pragma. The
// lexer takes that for a change of its state and returns no token. A struct or
// union is laid out with what is in force at its closing brace, or with the
// Microsoft layout if it has the attribute ms_struct.
package main

import "strings"

// msPrefix begins the pragma as the preprocessor writes it for the lexer.
const msPrefix = "#pragma ms_struct("

// pragmaMSStruct executes #pragma ms_struct; toks are the tokens after
// "ms_struct", which is at. It returns the token that stands for the pragma
// in the output, if one does.
func (p *preprocessor) pragmaMSStruct(at ppTok, toks []ppTok, line int) []ppTok {
	at.kind, at.noExpand = ppPragma, true
	if p.cpp {
		at.text = "#pragma " + spell(append([]ppTok{at}, toks...))
		return []ppTok{at}
	}
	if len(toks) == 0 || toks[0].kind != ppIdent || (toks[0].text != "on" && toks[0].text != "off" && toks[0].text != "reset") {
		p.warnAt(line, "incorrect use of '#pragma ms_struct on|off' - ignored")
		return nil
	}
	if len(toks) > 1 {
		p.warnAt(line, "extra tokens at end of '#pragma ms_struct' - ignored")
		return nil
	}
	p.msStruct = toks[0].text == "on"
	at.text = msPrefix + "off)"
	if p.msStruct {
		at.text = msPrefix + "on)"
	}
	return []ppTok{at}
}

// msPragma consumes the preprocessor's "#pragma ms_struct(on|off)" at the
// current position. It reports false if there is none.
func (l *lexer) msPragma() bool {
	rest, ok := strings.CutPrefix(l.src[l.pos:], msPrefix)
	if !ok {
		return false
	}
	end := strings.IndexByte(rest, ')')
	if end < 0 {
		return false
	}
	switch rest[:end] {
	case "on":
		l.ms = true
	case "off":
		l.ms = false
	default:
		return false
	}
	l.pos += len(msPrefix) + end + 1
	return true
}
