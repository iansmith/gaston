package main

import (
	"fmt"
	"os"
	"slices"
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

// The pragmas that GCC 13 has for this target, by its name for them: those of
// its preprocessor above, and those that it hands on to the compiler. Of any
// other it says, with -Wunknown-pragmas, which -Wall asks for:
//
//	#pragma omp parallel    ignoring '#pragma omp parallel'
//	#pragma startup(f)      ignoring '#pragma startup '
//
// that is the first token as it is written and the second if it is a name.
// The pragmas of ISO C are among the unknown ones, but for the one of the
// decimal floating types. GCC does not look at the pragmas when it only
// preprocesses: there they are all written out.
var knownPragmas = map[string]bool{
	"once": true, "push_macro": true, "pop_macro": true, "pack": true, "weak": true, "redefine_extname": true,
	"message": true, "scalar_storage_order": true, "region": true, "endregion": true,
}

var knownGCCPragmas = []string{
	"poison", "system_header", "dependency", "warning", "error", "pch_preprocess", // the preprocessor's
	"diagnostic", "optimize", "target", "push_options", "pop_options", "reset_options", "visibility", "ivdep", "unroll", "aarch64",
}

func init() {
	offByDefault["unknown-pragmas"] = []string{"all"}
	warningClasses = append(warningClasses, []struct{ text, class string }{
		{"ignoring '#pragma ", "unknown-pragmas"},
		{"ISO C does not support '#pragma STDC " + decimalPragma + "'", "pedantic"},
		{"'#pragma STDC " + decimalPragma + "'", "pragmas"},
	}...)
}

// unknownPragma is called with the tokens of a pragma, before it is executed.
// It reports whether GCC does not know the pragma, with what GCC says then.
func (p *preprocessor) unknownPragma(toks []ppTok, line int) bool {
	first, second := "", ""
	if len(toks) > 0 {
		first = toks[0].text
	}
	if len(toks) > 1 && toks[1].kind == ppIdent {
		second = toks[1].text
	}
	switch {
	case knownPragmas[first]:
	case first == "GCC" && slices.Contains(knownGCCPragmas, second):
	case first == "STDC" && second == decimalPragma:
		p.decimalConstants(toks[2:], line)
	default:
		if !p.cpp {
			p.warnAt(line, "ignoring '#pragma %s %s'", first, second)
		}
		return true
	}
	return false
}

// cppPragmas is how many of knownGCCPragmas are the preprocessor's.
const cppPragmas = 6

// pragmaWritten is called with the tokens of a pragma that the preprocessor
// has nothing more to do with. With -E, GCC writes out every pragma that is
// not one of its preprocessor's.
func (p *preprocessor) pragmaWritten(toks []ppTok) []ppTok {
	switch {
	case !p.cpp || len(toks) == 0:
	case toks[0].text == "once", toks[0].text == "push_macro", toks[0].text == "pop_macro":
	case toks[0].text == "GCC" && len(toks) > 1 && slices.Contains(knownGCCPragmas[:cppPragmas], toks[1].text):
	default:
		return p.pragmaKept(toks[0], toks[1:])
	}
	return nil
}

// decimalPragma is the pragma of TS 18661-2 that makes _Decimal64 the type of
// a floating constant without a suffix. ISO C does not have it, which GCC
// says with -pedantic; gaston has no decimal floating types, so that it can
// only be off.
const decimalPragma = "FLOAT_CONST_DECIMAL64"

// decimalConstants executes "#pragma STDC FLOAT_CONST_DECIMAL64 toks".
func (p *preprocessor) decimalConstants(toks []ppTok, line int) {
	if p.cpp {
		return
	}
	p.pedwarnAt(line, "ISO C does not support '#pragma STDC %s'", decimalPragma)
	switch {
	case len(toks) == 0 || !slices.Contains([]string{"ON", "OFF", "DEFAULT"}, toks[0].text):
		p.warnAt(line, "malformed '#pragma STDC %s', ignored", decimalPragma)
		return
	case toks[0].text == "ON":
		p.errorAt(line, "#pragma STDC %s ON is not supported: gaston has no decimal floating types", decimalPragma)
	}
	if len(toks) > 1 {
		p.warnAt(line, "junk at end of '#pragma STDC %s'", decimalPragma)
	}
}
