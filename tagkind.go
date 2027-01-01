package main

import "fmt"

// tagkind.go: struct, union and enum tags share one name space, and a tag
// names one kind of type in its scope (C11 6.7.2.3p1-3).

// A tag is what a scope knows of a tag declared in it.
type tag struct {
	keyword int  // STRUCT, UNION or ENUM
	defined bool // an enum whose constants were listed
	fresh   bool // an enum that its definition, or an underlying type, declared: no earlier reference here
}

// noteTag checks the use of the tag name after keyword against the declaration
// of that tag that is in scope, and records it if it declares the tag.
func (l *lexer) noteTag(name string, keyword int) {
	defines, fixed := l.structBodyFollows(), false
	if keyword == ENUM && !defines {
		fixed, defines = l.enumBaseAhead()
	}
	block := l.inner()
	info := block.tagKinds[name]
	if !defines && !fixed && (keyword == ENUM || !atTagDeclaration(l)) {
		// A reference: to the tag of an enclosing scope, if there is one.
		for _, s := range l.tagScopes() {
			if info == nil {
				info = s.tagKinds[name]
			}
		}
	}
	if info != nil && fixed {
		info.fresh = false
	}
	switch {
	case info == nil:
		if l.inForInit() {
			l.Error(fmt.Sprintf("'%s' is declared in the first clause of a for statement", name))
		}
		if block.tagKinds == nil {
			block.tagKinds = make(map[string]*tag)
		}
		block.tagKinds[name] = &tag{keyword, defines, defines || fixed}
		if keyword == UNION {
			l.sourceTypes.noteUnion(name)
		}
		l.declaresTag(keyword, name, l.tokPos)
	case info.keyword != keyword:
		l.Error(fmt.Sprintf("'%s' defined as wrong kind of tag", name))
	case defines && info.defined && keyword == ENUM:
		l.Error(fmt.Sprintf("redefinition of 'enum %s'", name))
	case defines:
		info.defined = true
		l.usesTag(keyword, name, "defined")
	}
}
