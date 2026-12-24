// pragmavis.go — #pragma GCC visibility, which gives the declarations that
// follow it a visibility as the attribute would.
//
// The forms are GCC's (c-pragma.cc, handle_pragma_visibility): push(v), with v
// one of default, internal, hidden and protected, and pop, which goes back to
// what was in force before the matching push. The macros in it are not
// expanded. Whatever GCC ignores with a warning is ignored with that warning
// here, and what GCC half does it half does: "push(hidden" pushes.
//
// The preprocessor keeps the stack and hands the parser only what results:
// "#pragma GCC visibility(hidden)" in its output, at the place of the pragma,
// with nothing between the parentheses when no pragma is in force. The lexer
// takes that for a change of its state and returns no token.
//
// A declaration of a function or an object with linkage that is made while a
// pragma is in force, and has no visibility attribute of its own, counts as
// one with the attribute (lexer.pragmaVisibility): among the declarations of
// a symbol the first that says a visibility decides, as with the attribute
// (GCC, c-decl.cc merge_decls). A function definition has what is in force
// where its body ends. Types, in C, have none.
package main

import "strings"

// visPrefix begins the pragma as the preprocessor writes it for the lexer.
const visPrefix = "#pragma GCC visibility("

// noVisibility is the state of the lexer when no pragma is in force; with
// one it is the visibility, an ELF st_other value, plus one.
const noVisibility = 0

var visibilityNames = [...]string{"default", "internal", "hidden", "protected"}

// visState is what the visibility pragmas so far have set.
type visState struct {
	vis   uint8   // what the last valid push named, an ELF st_other value
	on    bool    // declarations get it: GCC's visibility_options.inpragma
	stack []uint8 // what was in force before each push
}

// pragmaVisibility executes #pragma GCC visibility; toks are the tokens after
// "visibility", which is at. It returns the token that stands for the pragma
// in the output, if one does.
func (p *preprocessor) pragmaVisibility(at ppTok, toks []ppTok, line int) []ppTok {
	at.kind, at.noExpand = ppPragma, true
	if p.cpp {
		// -E leaves the pragma to the compiler, on a line of its own.
		at.text = "#pragma GCC " + spell(append([]ppTok{at}, toks...))
		return []ppTok{at}
	}
	if !p.vis.parse(toks, func(format string, args ...any) { p.warnAt(line, format, args...) }) {
		return nil
	}
	at.text = visPrefix + ")"
	if p.vis.on {
		at.text = visPrefix + visibilityNames[p.vis.vis] + ")"
	}
	return []ppTok{at}
}

// parse reads what follows "#pragma GCC visibility" and changes s by it. It
// reports whether s changed; warn takes what GCC says.
func (s *visState) parse(toks []ppTok, warn func(format string, args ...any)) (changed bool) {
	next := func() ppTok {
		if len(toks) == 0 {
			return ppTok{}
		}
		t := toks[0]
		toks = toks[1:]
		return t
	}
	switch action := next(); {
	case action.kind == ppIdent && action.text == "pop":
		n := len(s.stack) - 1
		if n < 0 {
			warn("no matching push for '#pragma GCC visibility pop'")
			return false
		}
		s.vis, s.stack, s.on = s.stack[n], s.stack[:n], n > 0

	case action.kind == ppIdent && action.text == "push":
		if !next().is("(") {
			warn("missing '(' after '#pragma GCC visibility push' - ignored")
			return false
		}
		name := next()
		if name.kind != ppIdent {
			warn("malformed '#pragma GCC visibility push'")
			return false
		}
		// GCC pushes before it looks at the name, so a pop matches this
		// push whatever the name is.
		s.stack = append(s.stack, s.vis)
		if vis, ok := visibilities[name.text]; ok {
			s.vis, s.on = vis, true
		} else {
			warn("'#pragma GCC visibility push()' must specify 'default', 'internal', 'hidden' or 'protected'")
		}
		if !next().is(")") {
			warn("missing '(' after '#pragma GCC visibility push' - ignored") // GCC's words
			return true
		}

	default:
		warn("'#pragma GCC visibility' must be followed by 'push' or 'pop'")
		return false
	}
	if len(toks) > 0 {
		warn("junk at end of '#pragma GCC visibility'")
	}
	return true
}

// visibilityPragma consumes the preprocessor's "#pragma GCC visibility(v)" at
// the current position and takes v for what is in force. It reports false if
// there is none.
func (l *lexer) visibilityPragma() bool {
	rest, ok := strings.CutPrefix(l.src[l.pos:], visPrefix)
	if !ok {
		return false
	}
	end := strings.IndexByte(rest, ')')
	if end < 0 {
		return false
	}
	vis := noVisibility
	if name := rest[:end]; name != "" {
		v, known := visibilities[name]
		if !known {
			return false
		}
		vis = int(v) + 1
	}
	l.vis = vis
	l.pos += len(visPrefix) + end + 1
	return true
}

// pragmaVisibility gives the declarations decls, just reduced and with their
// own attributes applied, the visibility of the pragma in force where they
// ended, unless a declaration of the symbol has said one before.
//
// What counts is what is in force behind the last token of the declaration,
// the ';' or, for a function definition, the brace that closes its body, as
// in GCC: a push inside the body that is still in force there counts for the
// function, and a pragma behind the declaration does not count for it. The
// parser reduces a declaration when the lexer has read that token and at most
// one more. If the token read last can end a declaration it is taken for the
// one that did, and the state behind it is the lexer's; otherwise it was read
// ahead, and the state is the one from before it (visBefore).
func (l *lexer) pragmaVisibility(decls []*Node) {
	vis := l.visBefore
	if l.prevTok == int(';') || l.prevTok == int('}') {
		vis = l.vis
	}
	if vis == noVisibility {
		return
	}
	for _, n := range decls {
		// A member, an automatic variable and a static one have no symbol
		// that a visibility could be for.
		if n.IsStatic || len(l.frames) > 0 && !n.IsExtern {
			continue
		}
		s := l.symAttrs[n.Name]
		if s == nil {
			s = &SymbolAttrs{}
			l.symAttrs[n.Name] = s
		}
		if !s.hasVis {
			s.Visibility, s.hasVis = uint8(vis-1), true
		}
	}
}
