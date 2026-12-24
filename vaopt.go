package main

import (
	"slices"
	"strings"
)

// vaopt.go: __VA_OPT__, which C2X took from C++20 and gcc 13 has in every
// mode. In the replacement list of a variadic macro "__VA_OPT__(tokens)"
// stands for the tokens if the call has variable arguments and for nothing if
// it has none, so that "f(a __VA_OPT__(,) __VA_ARGS__)" has its comma only
// when something follows it.
//
// What gcc 13 does, measured:
//
//   - The variable arguments count as none when their macro expansion has no
//     token: F(EMPTY) is F().
//   - The tokens are a replacement list of their own: parameters in them are
//     replaced, expanded unless they are operands of # or ##, and the # and
//     ## in them are executed. They may not begin or end with ## and may not
//     have a __VA_OPT__.
//   - For a ## outside, the whole is one operand as a parameter is: in
//     "x ## __VA_OPT__(a b) ## y" x is joined to a and b to y, and with no
//     variable arguments x is joined to y.
//   - "#__VA_OPT__(tokens)" is the string of what the tokens became, the
//     empty string with no variable arguments.
//   - A macro with a named variable parameter, GNU C's "args...", has it too.

// vaOpt parses the "__VA_OPT__(...)" or "#__VA_OPT__(...)" that toks, a part
// of the replacement list of def, begins with, and puts it at the end of
// def.body. It returns the number of tokens that it took: none if toks begins
// with something else or the macro is not variadic, in which the name means
// nothing. name is the macro's and line the line of its #define.
func (p *preprocessor) vaOpt(def *macroDef, name string, toks []ppTok, line int) (taken int, ok bool) {
	isOpt := func(t ppTok) bool { return t.kind == ppIdent && t.text == "__VA_OPT__" }
	at := 0
	if len(toks) > 1 && isHash(toks[0]) && isOpt(toks[1]) {
		at = 1
	}
	if !def.variadic || !isOpt(toks[at]) {
		return 0, true
	}
	bad := func(msg string) (int, bool) {
		p.errorAt(line, "#define %s: %s", name, msg)
		return 1, false
	}
	open, end := at+1, -1
	if open < len(toks) && !toks[open].is("(") {
		return bad("__VA_OPT__ must be followed by an open parenthesis")
	}
	for i, depth := open, 0; i < len(toks) && end < 0; i++ {
		switch {
		case toks[i].is("("):
			depth++
		case toks[i].is(")"):
			if depth--; depth == 0 {
				end = i
			}
		}
	}
	if end < 0 {
		return bad("unterminated __VA_OPT__")
	}
	group := bodyTok{ppTok: toks[0], param: -1, stringify: at == 1, opt: []bodyTok{}}
	for in, i := toks[open+1:end], 0; i < len(in); i++ {
		t := in[i]
		switch {
		case t.is("##") || t.is("%:%:"):
			if len(group.opt) == 0 || i == len(in)-1 {
				return bad("'##' cannot appear at either end of __VA_OPT__")
			}
			group.opt[len(group.opt)-1].paste = true
			continue
		case isOpt(t):
			return bad("__VA_OPT__ may not appear in a __VA_OPT__")
		}
		b := bodyTok{ppTok: t, param: -1}
		if isHash(t) {
			if i+1 < len(in) {
				b.param = def.paramIndex(in[i+1])
			}
			if b.param < 0 {
				return bad("'#' is not followed by a macro parameter")
			}
			b.stringify = true
			i++
		} else {
			b.param = def.paramIndex(t)
		}
		group.opt = append(group.opt, b)
	}
	def.body = append(def.body, group)
	return end + 1, true
}

// vaOptTokens returns what the __VA_OPT__ b of def becomes in a call with the
// arguments args, see substituteWith; pos is the position of its tokens.
// Nothing is returned for no tokens, which the caller makes a placemarker.
func (p *preprocessor) vaOptTokens(def *macroDef, name ppTok, args, expanded [][]ppTok, b bodyTok, pos srcPos) []ppTok {
	variable := len(def.params) - 1
	if expanded[variable] == nil {
		expanded[variable] = p.expandList(args[variable])
	}
	var toks []ppTok
	if len(expanded[variable]) > 0 {
		toks = p.substituteWith(&macroDef{params: def.params, variadic: true, body: b.opt}, name, args, expanded)
	}
	if b.stringify {
		return []ppTok{{kind: ppString, text: stringify(toks), line: name.line, outLine: name.outLine, pos: pos}}
	}
	return toks
}

// vaOptText returns the __VA_OPT__ b of def as -dM writes it.
func (def *macroDef) vaOptText(b bodyTok) string {
	var out strings.Builder
	if b.stringify {
		out.WriteString("#")
	}
	out.WriteString("__VA_OPT__(")
	for i, tok := range b.opt {
		if i > 0 && !b.opt[i-1].paste {
			out.WriteString(tok.ws)
		}
		if tok.stringify {
			out.WriteString("#" + def.params[tok.param])
		} else {
			out.WriteString(tok.text)
		}
		if tok.paste {
			out.WriteString(" ## ")
		}
	}
	return out.String() + ")"
}

// variableNames looks at the tokens of a line of f for __VA_ARGS__ and
// __VA_OPT__, which mean something only in the replacement list of a macro
// whose parameter list ends in "...". Anywhere else gcc 13 takes them as
// identifiers and says that they "can only appear in the expansion of" such a
// macro: a warning, an error with -pedantic-errors. That includes the macro
// with a named variable parameter, where __VA_OPT__ works all the same. When
// gcc is pedantic in a strict mode before C2X it says of every __VA_OPT__
// instead that it "is not available until C2X". Not in a system header, and
// not in the lines that #if skips.
func (p *preprocessor) variableNames(f *ppFile, toks []ppTok) {
	named := func(t ppTok) bool { return t.kind == ppIdent && (t.text == "__VA_ARGS__" || t.text == "__VA_OPT__") }
	if !slices.ContainsFunc(toks, named) || !f.conds[len(f.conds)-1].active {
		return
	}
	// The parameter list of a #define is toks[3:params].
	params := 0
	if len(toks) > 3 && isHash(toks[0]) && toks[1].text == "define" && toks[3].is("(") && toks[3].ws == "" {
		params = 4 + slices.IndexFunc(toks[4:], func(t ppTok) bool { return t.is(")") })
	}
	beforeC2X := cStd.strict && cStd.version < "202000L" && warnOpts.enabled("pedantic")
	variadic := false
	for i, t := range toks {
		switch {
		case t.is("...") && i < params && !toks[i-1].is("(") && !toks[i-1].is(","):
			// "args...": the two names stay identifiers
		case t.is("...") && i < params:
			variadic = true
		case !named(t):
		case t.text == "__VA_OPT__" && beforeC2X:
			p.pedwarnAt(t.line, "__VA_OPT__ is not available until C2X")
		case variadic:
		case t.text == "__VA_OPT__":
			p.pedwarnAt(t.line, "__VA_OPT__ can only appear in the expansion of a C++20 variadic macro")
		default:
			p.pedwarnAt(t.line, "__VA_ARGS__ can only appear in the expansion of a C99 variadic macro")
		}
	}
}

// What gcc 13 says of variadic macros when it is pedantic. The first two are
// of -Wvariadic-macros, which is on and acts only with -pedantic; the third
// has no -W name. The fourth, of -Wpedantic, is about any macro in C90.
const (
	namedVariadic = "ISO C does not permit named variadic macros"
	anonVariadic  = "anonymous variadic macros were introduced in C99"
	noVariable    = `ISO C99 requires at least one argument for the "..." in a variadic macro`
	emptyArgument = "invoking macro %s argument %d: empty macro arguments are undefined in ISO C90"
)

func init() {
	warningClasses = append([]struct{ text, class string }{
		{namedVariadic, "variadic-macros"},
		{anonVariadic, "variadic-macros"},
		{"empty macro arguments are undefined in ISO C90", "pedantic"},
	}, warningClasses...)
	warningGroups["variadic-macros"] = []string{"pedantic"} // -Werror=pedantic makes them errors
}

// variadicMacro is called for the "..." in the parameter list of the #define
// of def on line; named: a name stands before it, "args...", which is GNU C's.
// C90 has no variadic macro at all.
func (p *preprocessor) variadicMacro(def *macroDef, line int, named bool) {
	def.system = inSystemHeader(p.files[len(p.files)-1].name, line)
	switch {
	case !warnOpts.enabled("pedantic"):
	case named:
		p.pedwarnAt(line, namedVariadic)
	case cStd.version < "199901L":
		p.pedwarnAt(line, anonVariadic)
	}
}

// callEnds is called at the ")" that ends a call of the macro def, whose name
// is the token name, with the arguments args, before their number is checked.
//
// Until C2X a call must have something for the "...", if only an empty
// argument after a comma: gcc says so when it is pedantic in a strict mode,
// unless the macro is a system header's.
//
// C90 has no empty argument. gcc, pedantic in a C90 mode, reports each place
// where the replacement list takes one, other than as the operand of #; an
// argument is empty when it has no token, whatever its tokens expand to, and
// so is the variable argument that is not there. What a __VA_OPT__ has counts
// when the variable argument has a token, which is not quite gcc's rule, the
// expansion of it; it matters to no program, since the variadic macro is
// itself reported in these modes.
func (p *preprocessor) callEnds(def *macroDef, name ppTok, args [][]ppTok, end ppTok) {
	params := len(def.params)
	missing := def.variadic && len(args) == params-1
	if missing && !def.system && cStd.strict && cStd.version < "202000L" {
		p.extension(end.line, "%s", noVariable)
	}
	if cStd.version >= "199901L" || !warnOpts.enabled("pedantic") || len(args) != params && !missing {
		return
	}
	empty := func(param int) bool { return param >= len(args) || len(args[param]) == 0 }
	var report func(body []bodyTok)
	report = func(body []bodyTok) {
		for _, b := range body {
			switch {
			case b.opt != nil && !empty(params-1):
				report(b.opt)
			case b.opt == nil && b.param >= 0 && !b.stringify && empty(b.param) && !inSystemHeader(b.pos.file, b.pos.line):
				p.pedwarnAt(end.line, emptyArgument, name.text, b.param+1)
			}
		}
	}
	report(def.body)
}
