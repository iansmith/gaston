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
			ds.autos++
			if ds.automatic == "" {
				ds.automatic = "auto"
			}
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
// not a parameter or a member, against its place in the program. bound says that
// it has an asm label.
func (l *lexer) checkStorage(ds *DeclSpec, name string, isFunc, hasInit, bound bool) {
	file := l.atFileScope()
	switch word := ds.automatic; {
	case file && word == "register" && bound && !isFunc:
		// A global register variable: applyAsmLabel refuses it.
	case file && word != "":
		l.Error(fmt.Sprintf("file-scope declaration of '%s' specifies '%s'", name, word))
	case isFunc && word == "auto" && !ds.IsStatic && !l.inForHeader():
		l.gnuC(srcPos{}, nestedStorage, name) // of a nested function: nested.go
	case isFunc && (word != "" || ds.IsStatic && !file):
		l.Error(fmt.Sprintf("invalid storage class for function '%s'", name))
	case l.inForHeader() && (isFunc || ds.IsStatic || ds.IsExtern || ds.IsTypedef):
		l.Error(fmt.Sprintf("'%s', declared in the first clause of a for statement, is not an automatic variable", name))
	case !file && ds.IsExtern && hasInit:
		l.Error(fmt.Sprintf("'%s' has both 'extern' and an initializer", name))
	case word == "register" && ds.attrs.alignas > 0:
		l.Error(fmt.Sprintf("alignment specified for 'register' object '%s'", name))
	case ds.IsInline && ds.IsTypedef:
		l.pedantic(fmt.Sprintf("typedef '%s' declared 'inline'", name))
	case ds.IsInline && !isFunc:
		l.pedantic(fmt.Sprintf("variable '%s' declared 'inline'", name))
	}
	// _Noreturn is for functions only (C11 6.7.4p2).
	switch {
	case !ds.noreturn:
	case ds.IsTypedef:
		l.pedantic(fmt.Sprintf("typedef '%s' declared '_Noreturn'", name))
	case !isFunc:
		l.pedantic(fmt.Sprintf("variable '%s' declared '_Noreturn'", name))
	}
}

// transparent reports whether tok is one of the words that say nothing about
// what a declaration declares, so that what follows the tokens of a
// declaration need not know of them: __extension__, _Noreturn and attributes
// in brackets (stdattr.go).
func transparent(tok int) bool { return tok == EXTENSION || tok == NORETURN || tok == STD_ATTR }

// extensionAllows reports whether a diagnostic of class is not given in what
// __extension__ applies to. gcc turns off there what -Wpedantic and
// -Wpointer-arith name; what it reports without having been asked remains.
func extensionAllows(class string) bool { return class == "pedantic" || class == "pointer-arith" }

// extensionSilences reports that msg, which -pedantic-errors would make an
// error, is not given inside an __extension__. What only -Wextra asks for
// besides -pedantic is then a warning that -Wextra gives.
func (st *symTable) extensionSilences(msg string) bool {
	class := st.warningClass(msg)
	if class == "extra" {
		if warnOpts.on[class] {
			st.warn(msg)
		}
		return true
	}
	return extensionAllows(class)
}

// extended ends an __extension__: nodes are the expression or the
// declarations it stands in front of. The lexer and the parser know of it
// from the word to here, and the checks that follow by the mark on the nodes.
func (l *lexer) extended(nodes []*Node) []*Node {
	l.scope.extension--
	for _, n := range nodes {
		n.Extension = true
	}
	return nodes
}

// checkRegisterArray reports the use of an array that is, or is part of, an
// object declared register where the array becomes a pointer to its first
// element: that takes the address of the object (C11 6.3.2.1p3, where the
// behavior is undefined; GCC rejects it). The operands of sizeof, _Alignof,
// typeof and unary &, and what is subscripted, are not checked: see
// symTable.keepsArray.
func (st *symTable) checkRegisterArray(n *Node, errs *[]string) {
	if n.Type != TypeIntArray || !isLvalueForm(n) {
		return
	}
	if name := st.registerVar(n); name != "" && !st.nestedRegister(n) {
		*errs = append(*errs, fmt.Sprintf("address of register variable '%s' requested", name))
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
	switch class := warningClass(msg); {
	case l.scope.extension > 0 && extensionAllows(class):
	case pedanticErrorAt(l.srcPos, class):
		l.Error(msg)
	default:
		l.warn(msg)
	}
}

// registerVar returns the name of the variable declared "register" that the
// lvalue n designates or designates a part of, or "".
func (st *symTable) registerVar(n *Node) string {
	for {
		switch {
		case n.Kind == KindCompoundLit && n.IsRegister:
			return "compound literal"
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
