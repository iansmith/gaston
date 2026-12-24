package main

import "fmt"

// names.go: in one scope an ordinary identifier is declared once, unless all
// its declarations name the same object or function or the same type
// (C11 6.7p3). semcheck reports two variables of the same name; here the
// declarations that it does not see as such are told apart: enumeration
// constants, which are numbers by then, typedef names and parameters.

// named is how an ordinary identifier is declared.
type named int

const (
	nameOther named = iota + 1 // a variable or a function
	nameTypedef
	nameEnumConst
	nameParam
)

// declareName records that name is declared as kind in the innermost scope,
// and reports a declaration of another kind there. linked: the declaration
// refers to an object or function with linkage.
func (l *lexer) declareName(name string, kind named, linked bool) {
	l.declareIn(l.inner(), name, kind, linked)
	if !linked {
		l.hideCopyable(name)
	}
}

func (l *lexer) declareIn(s *lexScope, name string, kind named, linked bool) {
	if name == "" {
		return
	}
	prev := s.names[name]
	switch {
	case prev == 0:
		if s.names == nil {
			s.names = make(map[string]named)
		}
		s.names[name] = kind
	case kind == nameEnumConst && prev == nameEnumConst:
		l.Error(fmt.Sprintf("redeclaration of enumerator '%s'", name))
	case kind == nameParam && prev == nameParam:
		l.Error(fmt.Sprintf("redefinition of parameter '%s'", name))
	case kind == nameEnumConst || prev == nameEnumConst,
		prev == nameParam && (kind == nameTypedef || linked):
		l.Error(fmt.Sprintf("'%s' redeclared as different kind of symbol", name))
	}
}
