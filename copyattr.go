package main

import (
	"fmt"
	"strings"
)

// copyattr.go: __attribute__((copy(name))) gives what is declared the
// attributes that the declarations of another function or variable have had
// so far. gcc 13 copies them all but those that say how the symbol is linked,
// seen or inlined, which "in all likelihood only apply to the target": alias,
// always_inline, gnu_inline, ifunc, noinline, visibility, weak, weakref and
// target_clones. What is no attribute is not copied either: a mode, which
// only changed the type, _Alignas, _Noreturn, __thread.
//
// Of the attributes that gaston acts on (attrKinds) that leaves copiedKinds.
// The ones it ignores say as little on the copy as on the original. A copied
// attribute is applied as if it were written in the place of "copy", with
// the same errors and warnings: a section cannot be given to an automatic
// variable, a constructor is ignored on a variable, and so on.
//
// A limit, an error: the argument is the name of a function or a
// variable, in parentheses or not (gcc takes any expression and copies from
// the declaration it refers to). Where an attribute is that of a type, "copy"
// of a function or a variable copies nothing, in gcc too.

var copiedKinds = map[attrKind]bool{
	attrAligned: true, attrSection: true, attrConstructor: true, attrDestructor: true,
	attrReturnsTwice: true, attrNoInstrument: true, attrUsed: true, attrCleanup: true,
	attrNoReturn: true, attrReturns: true, attrOwn: true,
}

// What the argument of a copy attribute names: declAttr.num.
const (
	copyOfFunc = iota + 1
	copyOfVar
)

// copyArg returns the name that the argument of a copy attribute is and what
// it names (copyOfFunc, copyOfVar), or 0 with the error reported.
func (l *lexer) copyArg(arg string) (name string, of int) {
	name = strings.TrimSpace(arg)
	for strings.HasPrefix(name, "(") && strings.HasSuffix(name, ")") {
		name = strings.TrimSpace(name[1 : len(name)-1])
	}
	spelled, isName := identifierIn(name)
	if isName {
		name = spelled
	}
	constant := "'copy' attribute argument cannot be a constant arithmetic expression"
	switch e := l.sym.globals[name]; {
	case strings.HasPrefix(name, `"`):
		l.Error("'copy' attribute argument cannot be a string")
	case name != "" && (isDigit(name[0]) || name[0] == '\''):
		l.Error(constant)
	case !isName || l.typedefs[name] != nil && e == nil:
		l.Error("attribute 'copy' is supported only with the name of a function or a variable as its argument")
	case e != nil && e.decl == nil && e.isConst: // an enumeration constant
		l.Error(constant)
	case e != nil:
		return name, copyOfVar
	case l.sym.funcs[name] != nil && !l.sym.funcs[name].Predeclared:
		return name, copyOfFunc
	case len(l.frames) > 0:
		l.Error(fmt.Sprintf("'%s' undeclared (first use in this function)", name))
	default:
		l.Error(fmt.Sprintf("'%s' undeclared here (not in a function)", name))
	}
	return "", 0
}

// copyable records that the attribute a was applied to the declaration n, for
// a later copy. A member is not something that copy can name.
func (l *lexer) copyable(n *Node, a declAttr) {
	if !copiedKinds[a.kind] || l.frame.structBody {
		return
	}
	if l.copied == nil {
		l.copied = make(map[string][]declAttr)
	}
	// What a declaration in a block says is forgotten at the end of the block.
	restoreLater(l, l.copied, n.Name)
	had := l.copied[n.Name]
	l.copied[n.Name] = append(had[:len(had):len(had)], a)
}

// hideCopyable is called when name is declared in a block or a parameter list
// as something without linkage: until the end of that scope the name is no
// longer the one whose attributes were recorded.
func (l *lexer) hideCopyable(name string) {
	if _, ok := l.said[name]; ok && l.inner() != l.scope.scopes[0] {
		restoreLater(l, l.said, name)
		delete(l.said, name)
	}
	if _, ok := l.copied[name]; ok && l.inner() != l.scope.scopes[0] {
		restoreLater(l, l.copied, name)
		delete(l.copied, name)
	}
}

// applyCopy applies the copy attribute a to the declaration n: every
// attribute recorded for the name it gives, in the order of the program.
func (l *lexer) applyCopy(n *Node, a declAttr) {
	switch {
	case !l.frame.structBody && l.declaresFunction(n) != (a.num == copyOfFunc): // a member is of neither kind
		l.warn("'copy' attribute ignored on a declaration of a different kind than referenced symbol")
	case n.Name == a.str:
		l.warn("'copy' attribute ignored on a redeclaration of the referenced symbol")
	default:
		for _, b := range l.copied[a.str] {
			b = l.cloneOwn(b, l.srcPos)
			b.decl, b.copy = a.decl, true
			l.applyAttr(n, b)
		}
	}
}

// withCopies returns attrs with each copy attribute replaced by the
// attributes it copies, for a typedef name.
func (l *lexer) withCopies(attrs []declAttr) []declAttr {
	var out []declAttr
	for _, a := range attrs {
		if a.kind != attrCopy {
			out = append(out, a)
			continue
		}
		for _, b := range l.copied[a.str] {
			b = l.cloneOwn(b, l.srcPos)
			b.decl, b.copy = a.decl, true
			out = append(out, b)
		}
	}
	return out
}
