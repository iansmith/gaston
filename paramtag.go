package main

import "strings"

// paramtag.go: a struct, union or enum that a parameter list declares.
//
// The scope of such a tag is the parameter list, or that and the body of the
// function that it defines: no caller can name the type. In
//
//	void f(struct s *p);
//
// it is most often a forward declaration that is missing. GCC warns by
// default, of every one, where the parameter list ends, the last one first:
//
//	'struct s' declared inside parameter list will not be visible outside of this definition or declaration
//	anonymous struct declared inside parameter list will ...
//
// Not of a union without a tag, which a transparent_union parameter may be.
// The warning has no -W name. It is about the place of the tag, or of the
// keyword if there is none; what a system header declares gets none. The
// declarations of an old-style definition's parameters are no parameter list.

const paramTagInvisible = " declared inside parameter list will not be visible outside of this definition or declaration"

// paramTag is a tag, or a type without one, declared in a parameter list.
type paramTag struct {
	what string
	pos  srcPos
}

// tagWords are the keywords of tags as they are written.
var tagWords = map[int]string{STRUCT: "struct", UNION: "union", ENUM: "enum"}

// declaresTag notes that the tag name, "" for a type without one, is declared
// at pos after keyword, if a parameter list is the innermost scope and GCC
// speaks of the type.
func (l *lexer) declaresTag(keyword int, name string, pos srcPos) {
	how := "declared"
	if name == "" || l.structBodyFollows() {
		how = "defined"
	}
	l.usesTag(keyword, name, how)
	protos := l.scope.protos
	if len(protos) == 0 || l.inner() != protos[len(protos)-1] || keyword == UNION && name == "" {
		return
	}
	what := "anonymous " + tagWords[keyword]
	if name != "" {
		what = "'" + tagWords[keyword] + " " + name + "'"
	}
	p := protos[len(protos)-1]
	p.newTags = append(p.newTags, paramTag{what, pos})
}

// paramTags is called where the parameter list p ends.
func (l *lexer) paramTags(p *lexScope) {
	if l.old.cur != nil && p == l.old.cur.scope {
		return
	}
	defer func(at srcPos) { l.srcPos = at }(l.srcPos)
	for i := len(p.newTags) - 1; i >= 0; i-- {
		t := p.newTags[i]
		if inSystemHeader(t.pos.file, t.pos.line) || strings.HasPrefix(t.pos.file, "<") {
			continue
		}
		l.srcPos = t.pos
		l.warn(t.what + paramTagInvisible)
	}
	p.newTags = nil
}
