package main

import "fmt"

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
// list. attrAfter: an attribute stands between the declarator and the body.
func (l *lexer) beginBody(body *lexScope, attrAfter bool) {
	p := l.scope.fnProto
	if p == nil {
		return
	}
	if attrAfter {
		l.attrAfterDeclarator()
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

// attrAfterDeclarator is called for an attribute between the declarator of a
// function and its body, or the declarations of its parameters in the old
// style. GNU C has none there: it would be read as the beginning of such a
// declaration. clang has it there, and the headers of macOS write the
// availability of an inline function so.
func (l *lexer) attrAfterDeclarator() {
	if !targetSystem.macos {
		l.Error("attributes should be specified before the declarator in a function definition")
	}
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

// inParamList reports whether the next token stands in a parameter list, and in
// no braces there. The declarations of an old-style definition's parameters
// are no list.
func (l *lexer) inParamList() bool {
	protos := l.scope.protos
	if len(protos) == 0 {
		return false
	}
	p := protos[len(protos)-1]
	return p.depth == len(l.scope.scopes) && (l.old.cur == nil || p != l.old.cur.scope)
}

// forward is called behind the ";" of a parameter list (GNU C). The parameters
// in front of it are only declared, so that the types of others can use them:
//
//	int f(int n; int a[n][n], int n);
//
// Each has to follow in its place, with the same type.
func (l *lexer) forward(params []*Node) {
	p := l.scope.protos[len(l.scope.protos)-1]
	if p.forward == nil {
		l.gnuC(params[0].Pos, forwardParams)
	}
	for _, n := range params {
		if n.Name != "" {
			p.names[n.Name] = nameForward
		}
	}
	p.forward = append(p.forward, params...)
}

// sameAsForward checks the parameter n against its forward declaration.
func (l *lexer) sameAsForward(n *Node) {
	s := l.inner()
	if s.names[n.Name] != nameForward {
		return
	}
	for _, f := range s.forward {
		a, b := decay(typeOf(f)), decay(typeOf(n))
		if f.Name == n.Name && (!compatible(a, b) || a.quals() != b.quals()) {
			l.Error(fmt.Sprintf("conflicting types for '%s'", n.Name))
			return
		}
	}
}

// endForward completes the parameters that follow the forward declarations,
// and returns them. gcc says nothing if there are none, or "..." alone.
func (l *lexer) endForward(params []*Node) []*Node {
	if len(params) == 0 || params[0].Name == "..." {
		return params
	}
	p := l.scope.protos[len(l.scope.protos)-1]
	said := make(map[string]bool)
	var sizes []*Node
	for _, f := range p.forward {
		name := f.Name
		if name == "" {
			name = "({anonymous})"
		} else if p.names[name] != nameForward || said[name] {
			name = ""
		}
		if name != "" {
			said[f.Name] = true
			l.at(f.Pos, func() { l.Error(fmt.Sprintf("parameter '%s' has just a forward declaration", name)) })
		}
		sizes = append(sizes, f.Children...) // a later parameter may name its type
	}
	params[0].Children = append(sizes, params[0].Children...)
	return params
}
