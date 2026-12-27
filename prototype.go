package main

// prototype.go: a parameter list is a scope of its own (C11 6.2.1p4). The tags
// and enumeration constants declared in it end with it, except that the
// parameter list of a function definition and the body are one scope.

// beginProto is called by the parser where a parameter list begins.
func (l *lexer) beginProto() {
	t := &l.scope
	t.protos = append(t.protos, &lexScope{depth: len(t.scopes), pending: len(l.pending), tags: make(map[string]string)})
}

// endProto is called by the parser after the parenthesis that closes a
// parameter list. named: it follows a declared name, which a function
// definition may be the declaration of.
func (l *lexer) endProto(named bool) {
	t := &l.scope
	p := t.protos[len(t.protos)-1]
	t.protos = t.protos[:len(t.protos)-1]
	l.paramTags(p)
	for i := len(p.undo) - 1; i >= 0; i-- {
		p.undo[i]()
	}
	// In "T (*f(parameters))(more)" the first list has the parameters of f.
	if named && t.fnProto == nil && len(t.protos) == 0 && (len(t.scopes) == 1 || l.block() == l.top() && l.top().inDecl) {
		t.fnProto = p
	}
}

// beginBody gives the body of a function the declarations of its parameter
// list. attrAfter: an attribute stands between the declarator and the body,
// where GNU C has none: there it would be read as the beginning of an
// old-style parameter declaration.
func (l *lexer) beginBody(body *lexScope, attrAfter bool) {
	p := l.scope.fnProto
	if p == nil {
		return
	}
	if attrAfter {
		l.Error("attributes should be specified before the declarator in a function definition")
	}
	if p.star {
		l.Error("'[*]' not allowed in other than function prototype scope")
	}
	l.scope.fnProto = nil
	for _, declare := range p.undo {
		declare()
	}
	body.tags, body.tagKinds, body.names, body.undo = p.tags, p.tagKinds, p.names, p.undo
}

// inner returns the innermost scope that declarations belong to: a block, or
// a parameter list. In C90 a selection or iteration statement and its
// substatements are no blocks.
func (l *lexer) inner() *lexScope {
	s, protos := l.scope.scopes, l.scope.protos
	declares := func(s *lexScope) bool { return !s.aggregate && (s.stmt == 0 || cStd.version >= c99) }
	if len(protos) == 0 {
		i := len(s) - 1
		for ; !declares(s[i]); i-- {
		}
		return s[i]
	}
	p := protos[len(protos)-1]
	for i := len(s) - 1; i >= p.depth; i-- {
		if declares(s[i]) {
			return s[i]
		}
	}
	return p
}

// tagScopes returns the scopes that a tag may have been declared in, the
// innermost first.
func (l *lexer) tagScopes() []*lexScope {
	var out []*lexScope
	protos := l.scope.protos
	for i := len(l.scope.scopes) - 1; i >= 0; i-- {
		for ; len(protos) > 0 && protos[len(protos)-1].depth > i; protos = protos[:len(protos)-1] {
			out = append(out, protos[len(protos)-1])
		}
		out = append(out, l.scope.scopes[i])
	}
	return out
}
