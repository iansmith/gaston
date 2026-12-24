package main

import "slices"

// filefunc.go: __func__ and its GNU spellings where there is no function. For
// GCC they are arrays there too, one for the file.

// fileFuncNames are the strings that they have.
var fileFuncNames = map[string]string{"__func__": "", "__FUNCTION__": "", "__PRETTY_FUNCTION__": "top level"}

// noFuncSaid is what GCC says of the standard's name only.
const noFuncSaid = "'__func__' is not defined outside of function scope"

// fileFuncName is called with every name in an expression. It declares the
// funcNames that are used at file scope; those of a function's parameters are
// there as well, before the function has begun.
func (l *lexer) fileFuncName(name string) {
	switch {
	case !slices.Contains(funcNames, name):
		return
	case l.function != "":
		if l.old.cur != nil { // in the declaration of an old-style parameter, before the body
			l.noteDecls([]*Node{l.funcNameDecl(name)})
		}
		return
	}
	if name == "__func__" {
		l.pedantic(noFuncSaid)
	}
	n := l.fileFuncs[name]
	if n == nil {
		n = l.funcNameDecl(name)
		n.Children[0].Name = fileFuncNames[name]
		if l.fileFuncs == nil {
			l.fileFuncs = map[string]*Node{}
		}
		l.fileFuncs[name] = n
		l.pending = append(l.pending, n)
	}
	l.noteDecls([]*Node{n})
}
