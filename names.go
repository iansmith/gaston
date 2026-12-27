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
	nameForward // a parameter that a parameter list declares in front of its place
)

// predefinedType reports whether name is a type that GCC knows without a
// declaration. No object or function with linkage can have that name; the
// program may make it another type at file scope, as gcc lets it.
func predefinedType(name string) bool {
	switch name {
	case "__int128_t", "__uint128_t", "__builtin_va_list", "nullptr_t":
		return true
	}
	return false
}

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
	case prev == 0 && kind == nameOther && (linked || s == l.scope.scopes[0]) && predefinedType(name):
		l.Error(fmt.Sprintf("'%s' redeclared as different kind of symbol", name))
	case prev == 0:
		if s.names == nil {
			s.names = make(map[string]named)
		}
		s.names[name] = kind
	case kind == nameParam && prev == nameForward:
		s.names[name] = nameParam
	case kind == nameEnumConst && prev == nameEnumConst:
		l.Error(fmt.Sprintf("redeclaration of enumerator '%s'", name))
	case kind == nameParam && prev == nameParam:
		l.Error(fmt.Sprintf("redefinition of parameter '%s'", name))
	case kind == nameEnumConst || prev == nameEnumConst,
		(kind == nameTypedef) != (prev == nameTypedef),
		prev == nameParam && linked:
		l.Error(fmt.Sprintf("'%s' redeclared as different kind of symbol", name))
	}
}

// typedefHere returns the type that the innermost scope has declared name to
// be a typedef name for, nil if it has not: a typedef name may be declared
// again in its scope for the same type (C11 6.7p3).
func (l *lexer) typedefHere(name string) *CType {
	if l.atFileScope() {
		return l.fileTypedefs[name] // not the names the lexer predefines
	}
	return l.inner().types[name]
}

// typedefDeclared records the type that name is a typedef name for in the
// innermost scope. (The lexer has taken the name out of l.typedefs when it is
// declared again.)
func (l *lexer) typedefDeclared(name string, ct *CType) {
	if l.atFileScope() {
		l.fileTypedefs[name] = ct
		return
	}
	s := l.inner()
	if s.types == nil {
		s.types = make(map[string]*CType)
	}
	s.types[name] = ct
}

// sameType reports whether the compatible types a and b are one type: neither
// says more than the other, as an array with its bound or a function with its
// parameters would, and an enum is not the integer type it is compatible with.
func sameType(a, b *CType) bool {
	if a == nil || b == nil || a == b || a.Kind == TypeTypeof || b.Kind == TypeTypeof {
		return true
	}
	switch {
	case a.Enum != b.Enum:
		return false
	case a.IsFuncType:
		f, g := a.Fn, b.Fn
		if f == nil || g == nil {
			return true
		}
		if f.NoProto != g.NoProto || len(f.Params) != len(g.Params) || !sameType(orVoid(f.Ret), orVoid(g.Ret)) {
			return false
		}
		for i := range f.Params {
			if !sameType(f.Params[i], g.Params[i]) {
				return false
			}
		}
		return true
	case isPtrType(a.Kind) && isPtrType(b.Kind):
		return sameType(pointeeOf(a), pointeeOf(b))
	case a.Kind == TypeIntArray:
		return (a.Len == b.Len || a.Len < 0 && b.Len < 0) && sameType(a.Pointee, b.Pointee)
	}
	return true
}
