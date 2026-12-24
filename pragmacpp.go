package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// pragmacpp.go: the pragmas that GCC's preprocessor executes itself and does
// not hand on, as GCC 13 has them.
//
//	#pragma GCC poison a b
//	    From here on the identifiers are not to be written: "attempt to use
//	    poisoned "a"" wherever one is, in a directive too, but not in a group
//	    that is skipped nor in the text of a macro defined before. A macro of
//	    that name is gone: "poisoning existing macro "a"".
//	#pragma GCC system_header
//	    The rest of the file is a system header's: its warnings are not
//	    shown. In the file given to the compiler:
//	    "#pragma system_header ignored outside include file".
//	#pragma GCC warning "text", #pragma GCC error "text"
//	    "warning: text" and "error: text"; a warning that has no option, and
//	    is not shown in a system header. Macros are not expanded, the string
//	    is an ordinary one and what follows it is ignored.
//	#pragma once
//	    In the file given to the compiler: "#pragma once in main file".

// systemFrom has, for a file that became a system header by its own pragma,
// the line from which it is one.
var systemFrom = map[string]int{}

// inSystemHeader reports whether line of file is a system header's.
func inSystemHeader(file string, line int) bool {
	return systemHeaders[file] && line >= systemFrom[file]
}

// systemDiagnostic reports whether a diagnostic about file, whose text begins
// with prefix, "file:line: ", is one about a system header.
func systemDiagnostic(file, prefix string) bool {
	from, part := systemFrom[file]
	if !systemHeaders[file] || !part {
		return systemHeaders[file]
	}
	rest, _ := strings.CutPrefix(prefix, file+":")
	number, _, _ := strings.Cut(rest, ":")
	line, err := strconv.Atoi(number)
	return err != nil || line >= from
}

// plainWarning reports at line what GCC warns of without an option.
func (p *preprocessor) plainWarning(line int, format string, args ...any) {
	name := p.files[len(p.files)-1].name
	text, isError := warnOpts.diagnostic("", name, fmt.Sprintf("%s:%d: ", name, line), fmt.Sprintf(format, args...), "")
	if text != "" {
		fmt.Fprintln(os.Stderr, text)
	}
	if isError {
		p.errors++
	}
}

// pragmaGCC executes "#pragma GCC name toks" in f if it is one of the
// preprocessor's, and reports whether it is.
func (p *preprocessor) pragmaGCC(f *ppFile, name string, toks []ppTok, line int) bool {
	switch name {
	case "poison":
		p.poisons(toks, line)
	case "system_header":
		p.systemHeader(f, line)
	case "warning", "error":
		p.pragmaDiagnostic(name, toks, line)
	default:
		return false
	}
	return true
}

// poisons executes "#pragma GCC poison".
func (p *preprocessor) poisons(toks []ppTok, line int) {
	for _, t := range toks {
		if t.kind != ppIdent {
			p.errorAt(line, "invalid #pragma GCC poison directive")
			return
		}
		if p.poisoned[t.text] {
			continue
		}
		if p.defines[t.text] != nil {
			p.plainWarning(line, "poisoning existing macro %q", t.text)
			delete(p.defines, t.text)
		}
		if p.poisoned == nil {
			p.poisoned = make(map[string]bool)
		}
		p.poisoned[t.text] = true
	}
}

// usesPoisoned is called with the tokens of a line of f, those after the '#'
// if it is a directive, before the line is executed. GCC reports a poisoned
// identifier where it reads one: not in a group that it skips, not in what
// follows #elif, which it reads as if skipping, and not in the pragma that
// poisons. The name of a header is not an identifier.
func (p *preprocessor) usesPoisoned(f *ppFile, toks []ppTok, directive bool) {
	if len(p.poisoned) == 0 || !f.conds[len(f.conds)-1].active {
		return
	}
	if directive && len(toks) > 0 {
		rest := toks[1:]
		switch toks[0].text {
		case "elif", "elifdef", "elifndef", "else", "endif":
			return
		case "include", "include_next", "import":
			if len(rest) == 0 || rest[0].kind != ppIdent {
				return
			}
		case "pragma":
			if len(rest) > 1 && rest[0].text == "GCC" && rest[1].text == "poison" {
				return
			}
		}
		toks = rest
	}
	for _, t := range toks {
		if t.kind == ppIdent && p.poisoned[t.text] {
			p.errorAt(t.line, "attempt to use poisoned %q", t.text)
		}
	}
}

// systemHeader executes "#pragma GCC system_header" at line of f.
func (p *preprocessor) systemHeader(f *ppFile, line int) {
	switch {
	case len(p.files) == 1:
		p.plainWarning(line, "#pragma system_header ignored outside include file")
	case !f.system:
		f.system = true
		if !systemHeaders[f.name] {
			systemHeaders[f.name] = true
			systemFrom[f.name] = line + 1
		}
		p.marker(f, line+1, "")
	}
}

// onceInMain is called with "#pragma once" at line.
func (p *preprocessor) onceInMain(line int) {
	if len(p.files) == 1 {
		p.plainWarning(line, "#pragma once in main file")
	}
}

// pragmaDiagnostic executes "#pragma GCC warning" and "#pragma GCC error".
func (p *preprocessor) pragmaDiagnostic(name string, toks []ppTok, line int) {
	if len(toks) == 0 || toks[0].kind != ppString || toks[0].text[0] != '"' {
		p.errorAt(line, `invalid "#pragma GCC %s" directive`, name)
		return
	}
	text, err := strconv.Unquote(toks[0].text) // the escapes that C and Go share
	if err != nil {
		text = unescapeString(toks[0].text[1 : len(toks[0].text)-1])
	}
	if name == "error" {
		p.errorAt(line, "%s", text)
	} else {
		p.plainWarning(line, "%s", text)
	}
}
