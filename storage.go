package main

import (
	"fmt"
	"strings"
)

// storage.go: the constraints on storage-class specifiers (C11 6.7.1, 6.8.5p3,
// 6.9p2, 6.5.3.2p1). "register" and "auto" change nothing in the generated
// code, but they restrict where a declaration may stand and what may be done
// with the object.

// storageSpecifier is the storage-class specifier whose token is tok.
func storageSpecifier(tok int) specifier {
	return func(ds *DeclSpec) {
		ds.nStorage++
		switch tok {
		case TYPEDEF:
			ds.IsTypedef = true
		case STATIC:
			ds.IsStatic = true
		case EXTERN:
			ds.IsExtern = true
		case REGISTER:
			ds.automatic = "register"
		case AUTO:
			ds.automatic = "auto"
		}
	}
}

// inForHeader reports whether the parser is in the first clause of a for
// statement.
func (l *lexer) inForHeader() bool {
	top := l.top()
	return top.stmt == FOR && top.header
}

// inForInit reports whether a tag or an enumeration constant declared here
// belongs to the declaration that is the first clause of a for statement,
// which declares nothing but objects (C11 6.8.5p3). An expression in its
// place may declare them.
func (l *lexer) inForInit() bool {
	s := l.inner()
	return s.stmt == FOR && s.header && s.clause == 0 && s.inDecl
}

// checkStorage checks the storage class of the declaration of name, which is
// not a parameter or a member, against its place in the program.
func (l *lexer) checkStorage(ds *DeclSpec, name string, isFunc, hasInit bool) {
	file := l.atFileScope()
	switch word := ds.automatic; {
	case file && word != "":
		l.Error(fmt.Sprintf("file-scope declaration of '%s' specifies '%s'", name, word))
	case isFunc && (word != "" || ds.IsStatic && !file):
		l.Error(fmt.Sprintf("invalid storage class for function '%s'", name))
	case l.inForHeader() && (isFunc || ds.IsStatic || ds.IsExtern || ds.IsTypedef):
		l.Error(fmt.Sprintf("'%s', declared in the first clause of a for statement, is not an automatic variable", name))
	case !file && ds.IsExtern && hasInit:
		l.Error(fmt.Sprintf("'%s' has both 'extern' and an initializer", name))
	case word == "register" && ds.attrs.alignas > 0:
		l.Error(fmt.Sprintf("alignment specified for 'register' object '%s'", name))
	case ds.IsInline && !isFunc:
		l.pedantic(fmt.Sprintf("'%s' is declared 'inline' and is not a function", name))
	}
}

// checkDefinitionStorage checks the storage class of a function definition
// (C11 6.9.1p4).
func (l *lexer) checkDefinitionStorage(ds *DeclSpec) {
	switch ds.automatic {
	case "register":
		l.Error("function definition declared 'register'")
	case "auto":
		l.pedantic("function definition declared 'auto'")
	}
}

// pedantic reports what GCC diagnoses with -pedantic only: an error with
// -pedantic-errors, else a warning.
func (l *lexer) pedantic(msg string) {
	if pedanticErrors && warnOpts.pedanticError(warningClass(msg)) {
		l.Error(msg)
	} else {
		l.warn(msg)
	}
}

// registerVar returns the name of the variable declared "register" that the
// lvalue n designates or designates a part of, or "".
func (st *symTable) registerVar(n *Node) string {
	for {
		switch {
		case n.Kind == KindVar:
			if e := st.lookup(n.Name); e != nil && e.register {
				name, _, _ := strings.Cut(n.Name, ".") // block scope renames a hidden name to "name.N"
				return name
			}
			return ""
		case n.Kind == KindFieldAccess && n.Op == ".",
			n.Kind == KindIndexExpr && n.Children[0].Type == TypeIntArray:
			n = n.Children[0]
		default:
			return ""
		}
	}
}
