package main

import (
	"fmt"
	"slices"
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
	if !system && pedanticErrors && warnOpts.pedanticError(p.classOf(fmt.Sprintf(format, args...))) {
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

// classOf returns gcc's name for the warning msg: the one that the report set
// aside in p.class, when the text does not tell, or else the table's.
func (p *preprocessor) classOf(msg string) string {
	if p.class != nil {
		return *p.class
	}
	return warningClass(msg)
}

// as calls report, which reports warnings of class.
func (p *preprocessor) as(class string, report func()) {
	defer func(saved *string) { p.class = saved }(p.class)
	p.class = &class
	report()
}

// predefined is the name of the text that defines the compiler's own macros,
// which may define a macro twice.
const predefined = "<builtin>"

// builtinMacros are the macros that the preprocessor computes and gcc lets a
// program replace under -Wbuiltin-macro-redefined.
var builtinMacros = map[string]bool{
	"__FILE__": true, "__BASE_FILE__": true, "__FILE_NAME__": true,
	"__DATE__": true, "__TIME__": true, "__TIMESTAMP__": true,
}

// guardedMacros are the names that gcc marks: defining one is reported even
// when nothing changes, and so is undefining it, also once the program has
// defined it. The value tells the operators, which are no macros here.
var guardedMacros = map[string]bool{
	"__LINE__": false, "__INCLUDE_LEVEL__": false, "__COUNTER__": false,
	"__STDC__": false, "__STDC_VERSION__": false, "__STDC_HOSTED__": false,
	"__has_include": true, "__has_include_next": true, "__has_attribute": true,
	"__has_cpp_attribute": true, "__has_c_attribute": true, "__has_builtin": true,
	"_Pragma": true,
}

func guarded(name string) bool {
	_, ok := guardedMacros[name]
	return ok
}

// redefining reports a #define of name that changes its definition, which C
// forbids (C11 6.10.3p2) and old programs do instead of #undef: gcc takes the
// new definition, with a warning.
func (p *preprocessor) redefining(name string, def *macroDef, line int) {
	old := p.defines[name]
	switch {
	case p.files[len(p.files)-1].name == predefined:
	case guarded(name):
		p.pedwarnAt(line, "%q redefined", name)
	case old == nil || sameDefinition(old, def):
	case old.dynamic != nil && builtinMacros[name]:
		p.as("builtin-macro-redefined", func() { p.pedwarnAt(line, "%q redefined", name) })
	default:
		p.as("", func() { p.pedwarnAt(line, "%q redefined", name) })
	}
}

// undefining reports the #undef of a macro that is the preprocessor's own.
// Unlike a redefinition it stays a warning with -pedantic-errors.
func (p *preprocessor) undefining(name string, line int) {
	old := p.defines[name]
	switch {
	case p.files[len(p.files)-1].name == predefined:
	case guarded(name) && (old != nil || guardedMacros[name]):
		p.warnAt(line, "undefining %q", name)
	case old != nil && old.dynamic != nil && builtinMacros[name]:
		p.as("builtin-macro-redefined", func() { p.warnAt(line, "undefining %q", name) })
	}
}

// sameDefinition reports whether two definitions of a macro are the same in the
// sense of C11 6.10.3p2: both object-like or both function-like, the same
// parameters with the same spelling, and the same replacement list, where
// white space counts only as present or absent between two tokens.
func sameDefinition(a, b *macroDef) bool {
	if a.dynamic != nil || b.dynamic != nil || (a.params == nil) != (b.params == nil) ||
		a.variadic != b.variadic || !slices.Equal(a.params, b.params) || len(a.written) != len(b.written) {
		return false
	}
	for i, t := range a.written {
		u := b.written[i]
		if t.text != u.text || i > 0 && (t.ws == "") != (u.ws == "") {
			return false
		}
	}
	return true
}

// endsInSplice reports that the last line of f, which has just been read,
// ends in a backslash: there is no line to join it to. gcc drops the
// backslash, with a warning that names the line where the joined lines begin.
// The line gets the newline that every other line has and that the reader
// counts on: without it a "//" comment there had no end. complete: the file
// ended in a newline; if not, the backslash is its last character and no
// splice at all.
func (p *preprocessor) endsInSplice(f *ppFile, complete bool) {
	n := len(f.splices)
	if n == 0 || f.splices[n-1] != len(f.src) {
		return
	}
	if !complete {
		f.splices = f.splices[:n-1]
		f.src += "\\\n"
		return
	}
	start := strings.LastIndexByte(f.src, '\n') + 1
	line := strings.Count(f.src, "\n") + 1
	for _, at := range f.splices {
		if at < start {
			line++ // a line that was joined to one before the last
		}
	}
	f.src += "\n"
	p.pedwarnAt(line, "backslash-newline at end of file")
}

// extension reports the use of something that is GNU C's and not C's, which
// gcc's preprocessor says only when it is pedantic. The message has no -W name
// of its own: -Werror=pedantic and -Wno-error=pedantic do not act on it.
func (p *preprocessor) extension(line int, format string, args ...any) {
	if warnOpts.enabled("pedantic") {
		p.pedwarnAt(line, format, args...)
	}
}

// ident checks #ident and #sccs, which give the object file a comment that
// gaston does not write. The operand is one string literal, after macro
// expansion.
func (p *preprocessor) ident(dir string, toks []ppTok, line int) {
	p.extension(line, "#%s is a GCC extension", dir)
	plain := len(toks) > 0 && toks[0].kind == ppString
	if !plain {
		toks = p.expandList(toks)
	}
	if len(toks) == 0 || toks[0].kind != ppString || toks[0].text[0] != '"' {
		p.errorAt(line, "invalid #%s directive", dir)
	}
	p.extraTokens(dir, len(toks) > 1, line)
}
