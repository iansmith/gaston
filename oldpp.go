package main

import (
	"fmt"
	"os"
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
	system := inSystemHeader(p.files[len(p.files)-1].name, line)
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

// freestanding is -ffreestanding, which -fhosted undoes: the program does not
// run in a hosted environment, and main is a function like any other.
var freestanding bool

// hostedMacros returns the directives that adapt the predefined macros to
// it. They are the compiler's own, and not what "-U__STDC_HOSTED__
// -D__STDC_HOSTED__=0" is, of which GCC and gaston have a warning.
func hostedMacros() string {
	if freestanding {
		return "#undef __STDC_HOSTED__\n#define __STDC_HOSTED__ 0\n"
	}
	return ""
}

// builtinMacros are the macros that the preprocessor computes and gcc lets a
// program replace under -Wbuiltin-macro-redefined.
var builtinMacros = map[string]bool{
	"__FILE__": true, "__BASE_FILE__": true, "__FILE_NAME__": true,
	"__DATE__": true, "__TIME__": true, "__TIMESTAMP__": true,
}

// guardedMacros are the names that gcc marks: defining one that is defined is
// reported even when nothing changes, and so is undefining it, also once the
// program has defined it. The value tells the operators, which are no macros
// here.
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
	case guarded(name) && (old != nil || guardedMacros[name]):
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
		f.splices, f.spaced = f.splices[:n-1], f.spaced[:n-1]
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

// includeForm reports the two forms of #include that are GNU C's, as gcc 13
// does. #import, which reads a file once, it calls deprecated unless it is
// pedantic; #include_next has nothing after the place where the source file
// was found, which no search found, and so looks for the header like #include.
func (p *preprocessor) includeForm(dir string, line int) {
	switch dir {
	case "import":
		p.deprecated(line, "#import is a GCC extension", "#import is a deprecated GCC extension")
	case "include_next":
		p.extension(line, "#include_next is a GCC extension")
		if len(p.files) == 1 && p.forced == 0 {
			p.warnAt(line, "#include_next in primary source file")
		}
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

// ── assertions ───────────────────────────────────────────────────────────────

// An assertion is a predicate with an answer, "machine(vax)": #assert makes it
// true, #unassert false again, and "#machine(vax)" in a #if tests it, as
// "#machine" tests whether the predicate has any answer. They are System V's,
// and gcc keeps them and calls them deprecated. Predicates are no macros:
// they have a name space of their own, and neither they nor the answers are
// macro-expanded.

// assertFlags is the flag.Value of -A, which asserts from the command line:
// "-A machine=vax" is "#assert machine(vax)", "-A -machine=vax" the #unassert
// of it and "-A -machine" that of every answer. Like a -U it is kept in the
// list of the -D options, marked, and takes effect in its place among them.
type assertFlags struct{ defines *defineFlags }

const assertMark = "\x01"

func (a assertFlags) String() string { return "" }

func (a assertFlags) Set(assertion string) error {
	*a.defines = append(*a.defines, assertMark+assertion)
	return nil
}

// assertionDirective returns the directive that the operand of -A stands for.
// As in gcc the first "=" is the parenthesis before the answer; without one
// the operand is the directive's as it is, "-A 'machine(vax)'".
func assertionDirective(assertion string) string {
	dir := "#assert "
	if rest, ok := strings.CutPrefix(assertion, "-"); ok {
		dir, assertion = "#unassert ", rest
	}
	if pred, answer, ok := strings.Cut(assertion, "="); ok {
		assertion = pred + "(" + answer + ")"
	}
	return dir + assertion + "\n"
}

// systemAnswers are the assertions gcc 13 starts with on Linux, all of the
// predicate "system". On AArch64 it has none for "cpu" and "machine".
var systemAnswers = []string{"linux", "unix", "posix"}

// answers returns the answers of every predicate that has one.
func (p *preprocessor) answers() map[string][][]ppTok {
	if p.asserted == nil {
		p.asserted = map[string][][]ppTok{}
		for _, a := range systemAnswers {
			p.asserted["system"] = append(p.asserted["system"], []ppTok{{kind: ppIdent, text: a}})
		}
	}
	return p.asserted
}

// deprecated reports the use of an extension that gcc calls deprecated: as an
// extension where gcc is pedantic, and as deprecated, which -Wno-deprecated
// silences, where it is not.
func (p *preprocessor) deprecated(line int, extension, deprecated string) {
	if warnOpts.enabled("pedantic") {
		p.pedwarnAt(line, "%s", extension)
	} else {
		p.warnAt(line, "%s", deprecated)
	}
}

// readAssertion reads "predicate" or "predicate(answer)" in the directive dir.
// next gives the tokens unexpanded, and ppEOF after the last; unread puts one
// back. Only a #if may go on after a predicate without an answer, and only
// #assert needs the answer. The answer ends at the first ")".
func readAssertion(dir string, next func() ppTok, unread func(ppTok)) (pred string, answer []ppTok, err error) {
	name := next()
	switch {
	case name.kind == ppEOF:
		return "", nil, fmt.Errorf("assertion without predicate")
	case name.kind != ppIdent:
		return "", nil, fmt.Errorf("predicate must be an identifier")
	}
	if t := next(); !t.is("(") {
		if dir == "if" || dir == "unassert" && t.kind == ppEOF {
			unread(t)
			return name.text, nil, nil
		}
		return "", nil, fmt.Errorf("missing '(' after predicate")
	}
	for {
		t := next()
		switch {
		case t.kind == ppEOF:
			return "", nil, fmt.Errorf("missing ')' to complete answer")
		case !t.is(")"):
			answer = append(answer, t)
		case len(answer) == 0:
			return "", nil, fmt.Errorf("predicate's answer is empty")
		default:
			return name.text, answer, nil
		}
	}
}

// sameAnswer reports whether two answers are one: the same tokens, with white
// space between the same ones.
func sameAnswer(a, b []ppTok) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].text != b[i].text || i > 0 && (a[i].ws == "") != (b[i].ws == "") {
			return false
		}
	}
	return true
}

// assertion executes #assert and #unassert. An #unassert without an answer
// takes all the answers of the predicate away.
func (p *preprocessor) assertion(dir string, toks []ppTok, line int) {
	if p.files[len(p.files)-1].name != "<cmdline>" { // gcc says nothing of -A
		p.deprecated(line, "#"+dir+" is a GCC extension", "#"+dir+" is a deprecated GCC extension")
	}
	i := 0
	next := func() ppTok {
		if i == len(toks) {
			return ppTok{kind: ppEOF}
		}
		i++
		return toks[i-1]
	}
	pred, answer, err := readAssertion(dir, next, func(ppTok) {})
	if err != nil {
		p.errorAt(line, "%v", err)
		return
	}
	all := p.answers()
	at := slices.IndexFunc(all[pred], func(a []ppTok) bool { return sameAnswer(a, answer) })
	switch {
	case answer == nil:
		delete(all, pred)
		return
	case dir == "unassert" && at >= 0:
		all[pred] = slices.Delete(all[pred], at, at+1)
	case dir == "unassert":
	case at >= 0:
		p.warnAt(line, "%q re-asserted", pred)
		return
	default:
		all[pred] = append(all[pred], answer)
	}
	p.extraTokens(dir, i < len(toks), line)
}

// assertionTest evaluates the test of an assertion in a #if, of which the #
// was read; line is the line of that. gcc says nothing about the test in a
// #elif: it gets there by skipping a group, and still is skipping.
func (p *preprocessor) assertionTest(line int) (bool, error) {
	if conds := p.files[len(p.files)-1].conds; conds[len(conds)-1].active {
		p.deprecated(line, "assertions are a GCC extension", "assertions are a deprecated extension")
	}
	saved := p.collecting
	p.collecting = true // no macro is expanded
	defer func() { p.collecting = saved }()
	pred, answer, err := readAssertion("if", p.next, func(t ppTok) {
		if t.kind != ppEOF {
			p.pushTokens([]ppTok{t}, nil)
		}
	})
	if err != nil {
		return false, err
	}
	answers := p.answers()[pred]
	same := func(a []ppTok) bool { return sameAnswer(a, answer) }
	return len(answers) > 0 && (answer == nil || slices.ContainsFunc(answers, same)), nil
}

// ── trigraphs ────────────────────────────────────────────────────────────────

// trigraphsOption is -trigraphs: the trigraphs are replaced in GNU C too.
var trigraphsOption bool

// replaceTrigraphs returns the text of f with its trigraphs replaced where gcc
// replaces them, in ISO C and with -trigraphs, and reports them as gcc does:
// each one that it leaves alone, unless -Wno-trigraphs, and each one that it
// replaces if -Wtrigraphs or -Wall ask. In a comment only a ??/ that ends its
// line counts, as it changes where the comment ends.
func (p *preprocessor) replaceTrigraphs(f *ppFile, src string) string {
	if !strings.Contains(src, "??") {
		return src
	}
	replacing := cStd.strict || trigraphsOption
	report := warnOpts.enabled("trigraphs")
	if replacing {
		report = warnOpts.asked("trigraphs")
	}
	if report {
		p.files = append(p.files, f) // the file of the warnings
		p.reportTrigraphs(src, replacing)
		p.files = p.files[:len(p.files)-1]
	}
	if replacing {
		return trigraphs.Replace(src)
	}
	return src
}

// trigraphChars are the third characters of the trigraphs and, at the same
// place, what each trigraph stands for.
const trigraphChars, trigraphValues = `=(/)'<!>-`, `#[\]^{|}~`

// reportTrigraphs reads src as far as needed to tell the comments from the
// rest: string literals and character constants, which end with their line
// at the latest, and backslashes that join two lines, wherever they are.
func (p *preprocessor) reportTrigraphs(src string, replacing bool) {
	const (
		code         = iota
		slash        // after a / in code
		lineComment  // after //
		blockComment // after /*
		star         // after a * in a block comment
	)
	// endsLine: only white space is left on the line from i on.
	endsLine := func(i int) bool {
		rest := strings.TrimLeft(src[i:], " \t\f\v")
		return rest == "" || rest[0] == '\n'
	}
	state, line, i := code, 1, 0
	// read returns the next character, and 0 at the end: what a trigraph
	// stands for where they are replaced, and never a backslash that joins
	// two lines.
	read := func() byte {
		for i < len(src) {
			c, n := src[i], 1
			if c == '?' && i+2 < len(src) && src[i+1] == '?' {
				if t := strings.IndexByte(trigraphChars, src[i+2]); t >= 0 {
					if state <= slash || src[i+2] == '/' && endsLine(i+3) {
						if replacing {
							p.warnAt(line, "trigraph ??%c converted to %c", src[i+2], trigraphValues[t])
						} else {
							p.warnAt(line, "trigraph ??%c ignored, use -trigraphs to enable", src[i+2])
						}
					}
					if replacing {
						c, n = trigraphValues[t], 3
					}
				}
			}
			i += n
			if c == '\n' || c == '\\' && endsLine(i) {
				line++
			}
			if c != '\\' || !endsLine(i) || i == len(src) {
				return c
			}
			i += strings.IndexByte(src[i:], '\n') + 1
		}
		return 0
	}
	var quote byte // of the literal being read, in code
	escaped := false
	for c := read(); c != 0; c = read() {
		if state == slash {
			switch c {
			case '/':
				state = lineComment
			case '*':
				state = blockComment
			default:
				state = code
			}
			if state != code {
				continue
			}
		}
		switch {
		case escaped:
			escaped = false
		case state == lineComment:
			if c == '\n' {
				state = code
			}
		case state == blockComment:
			if c == '*' {
				state = star
			}
		case state == star:
			switch c {
			case '/':
				state = code
			case '*':
			default:
				state = blockComment
			}
		case quote != 0:
			escaped = c == '\\'
			if c == quote || c == '\n' {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '/':
			state = slash
		}
	}
}

// fileName is the value of __FILE_NAME__: the name of the file being read, as
// __FILE__ has it, without its directories.
func fileName(p *preprocessor) string {
	name := p.files[len(p.files)-1].name
	return name[strings.LastIndexByte(name, '/')+1:]
}

// fileTimestamp is the value of __TIMESTAMP__: when the file being read was
// last changed, in the local time and as asctime writes it. #line does not
// change the file, and SOURCE_DATE_EPOCH is not asked, as in GCC. Text that
// is no file has the time of the compilation.
func fileTimestamp(p *preprocessor) string {
	changed := p.started
	if path := p.files[len(p.files)-1].path; path != "" {
		info, err := os.Stat(path)
		if err != nil {
			return "??? ??? ?? ??:??:?? ????"
		}
		changed = info.ModTime()
	}
	return changed.Local().Format("Mon Jan _2 15:04:05 2006")
}
