// targetpragma.go — #pragma GCC target with those that save and restore it, and
// __attribute__((target)): which function is for which features of the target.
package main

import "strings"

// targetPrefix begins what the preprocessor writes for the lexer where a
// pragma has changed the target: the new one follows, nothing if it is the
// command's, and ")". The first is for the target pragma itself, which cannot
// stand in a function, the other for those that save and restore.
const (
	targetPrefix  = "#pragma GCC target("
	optionsPrefix = "#pragma GCC options("
)

// targetState is what the pragmas so far have set.
type targetState struct {
	now   targetFeatures // nil if none is in force
	stack []targetFeatures
}

// pragmaTarget executes #pragma GCC target, push_options, pop_options and
// reset_options; toks are the tokens after its name, which is at.
func (p *preprocessor) pragmaTarget(at ppTok, toks []ppTok, line int) []ppTok {
	name := at.text
	at.kind, at.noExpand = ppPragma, true
	if p.cpp {
		at.text = "#pragma GCC " + spell(append([]ppTok{at}, toks...))
		return []ppTok{at}
	}
	s := &p.target
	prefix := optionsPrefix
	switch name {
	case "target":
		prefix = targetPrefix
		t, ok := p.targetStrings(s.current(), toks, line)
		if !ok {
			return nil
		}
		s.now = t
	case "push_options":
		s.stack = append(s.stack, s.now)
	case "reset_options":
		s.now = nil
	case "pop_options":
		if len(s.stack) == 0 {
			p.warnAt(line, "'#pragma GCC pop_options' without a corresponding '#pragma GCC push_options'")
			return nil
		}
		s.now, s.stack = s.stack[len(s.stack)-1], s.stack[:len(s.stack)-1]
	}
	if name != "target" && len(toks) > 0 {
		p.warnAt(line, "junk at end of '#pragma %s'", name)
	}
	if name == "push_options" {
		return nil
	}
	if now := s.current(); now != p.macrosOf {
		q := *p // which shares the table of the macros, but not what is being read
		q.files, q.base, q.contexts = nil, nil, nil
		q.process(now.macros(), predefined)
		p.macrosOf = now
	}
	at.text = prefix
	if s.now != nil {
		at.text += s.now.text()
	}
	at.text += ")"
	return []ppTok{at}
}

func (s *targetState) current() targetFeatures {
	if s.now != nil {
		return s.now
	}
	return tgt.front.features()
}

// targetStrings reads the strings of a target pragma, in parentheses or not,
// and applies them to t.
func (p *preprocessor) targetStrings(t targetFeatures, toks []ppTok, line int) (targetFeatures, bool) {
	paren := len(toks) > 0 && toks[0].is("(")
	if paren {
		toks = toks[1:]
	}
	if len(toks) == 0 || toks[0].kind != ppString {
		p.warnAt(line, "'#pragma GCC option' is not a string")
		return t, false
	}
	var list []string
	for {
		text := ""
		for len(toks) > 0 && toks[0].kind == ppString {
			s, _ := attrString(toks[0].text)
			text += s
			toks = toks[1:]
		}
		list = append(list, text)
		if len(toks) == 0 || !toks[0].is(",") {
			break
		}
		toks = toks[1:]
		if len(toks) == 0 || toks[0].kind != ppString {
			break // gcc takes the comma
		}
	}
	if paren {
		if len(toks) == 0 || !toks[0].is(")") {
			p.warnAt(line, "'#pragma GCC target (string [,string]...)' does not have a final ')'")
			return t, false
		}
		toks = toks[1:]
	}
	if len(toks) > 0 {
		p.errorAt(line, "'#pragma GCC target' string is badly formed")
		return t, false
	}
	for _, s := range list {
		next, errs := t.change(s)
		for _, e := range errs {
			p.errorAt(line, "%s", e)
		}
		if errs != nil {
			return t, false
		}
		t = next
	}
	return t, true
}

// targetPragma consumes what the preprocessor wrote for one of these pragmas
// at the current position, and reports whether there is one.
func (l *lexer) targetPragma() bool {
	rest, own := strings.CutPrefix(l.src[l.pos:], targetPrefix)
	if !own {
		var ok bool
		if rest, ok = strings.CutPrefix(l.src[l.pos:], optionsPrefix); !ok {
			return false
		}
	}
	end := strings.IndexByte(rest, ')')
	if end < 0 {
		return false
	}
	if own && len(l.frames) > 0 {
		l.Error("'#pragma GCC option' is not allowed inside functions")
	}
	l.target = nil
	if t, ok := tgt.front.featuresOf(rest[:end]); ok {
		l.target = t
	}
	l.pos = len(l.src) - len(rest) + end + 1
	return true
}

// declaredTarget gives the functions among decls, just reduced, the target of
// the pragma in force and of the attributes attrs. As in gcc one that has
// neither has that of an earlier declaration (finishProgram).
func (l *lexer) declaredTarget(decls []*Node, attrs []declAttr) {
	pragma := l.targetBefore
	if l.prevTok == int(';') || l.prevTok == int('}') {
		pragma = l.target
	}
	for i, n := range decls {
		if !l.declaresFunction(n) {
			continue
		}
		t, given := tgt.front.features(), pragma != nil
		if given {
			t = pragma
		}
		for _, a := range attrs {
			if a.kind != attrTarget || a.decl != allDeclarators && a.decl != i {
				continue
			}
			given = true
			for _, s := range strings.Split(a.str, "\x00") {
				next, errs := t.change(s)
				for _, e := range errs {
					l.Error(e)
				}
				t = next
			}
		}
		if given {
			n.Target = t
			s := l.symAttrs[n.Name]
			if s == nil {
				s = &SymbolAttrs{}
				l.symAttrs[n.Name] = s
			}
			s.target = t
		}
	}
}

// targetArgs returns the strings of a target attribute, separated by NUL.
func targetArgs(arg string) (string, bool) {
	var list []string
	for arg != "" {
		end := attrArgEnd(arg)
		s, ok := attrString(strings.TrimSpace(arg[:end]))
		if !ok {
			return "", false
		}
		list = append(list, s)
		arg = strings.TrimPrefix(arg[end:], ",")
	}
	return strings.Join(list, "\x00"), true
}

// attrArgEnd returns where the first argument in arg ends.
func attrArgEnd(arg string) int {
	quoted := false
	for i := 0; i < len(arg); i++ {
		switch {
		case quoted && arg[i] == '\\':
			i++
		case arg[i] == '"':
			quoted = !quoted
		case !quoted && arg[i] == ',':
			return i
		}
	}
	return len(arg)
}

// targetOf returns the target of the function n, the command's for nil.
func targetOf(n *Node) targetFeatures {
	if n != nil && n.Target != nil {
		return n.Target
	}
	return tgt.front.features()
}
