package main

import (
	"fmt"
	"os"
)

// staticfn.go: "'f' used but never defined", which GCC 13 says of a function
// with internal linkage that the file uses and does not define (C11 6.9p3: an
// identifier with internal linkage that is used in an expression has one
// definition in the translation unit). It is a warning, an error with
// -pedantic-errors, at the last declaration of the function, and GCC gives it
// for a declaration of a system header too: the end of the file is the
// program's. The linker then misses the function, as GCC's does.
//
// A use, to GCC, is the name in any expression but the operand of sizeof,
// typeof or _Alignof: the operand and the associations of _Generic are uses,
// and so is dead code. A type name as the operand of sizeof or typeof has its
// expressions evaluated if they are not constant, so they are uses too; in
// _Alignof nothing is.

// staticFuncs is what the lexer knows of the uses of the functions with
// internal linkage.
type staticFuncs struct {
	uses  []string                      // their names, as expressions, so far
	last  map[string]srcPos             // the last declaration of each function
	local map[*lexScope]map[string]bool // the functions that a block declares
}

// staticDeclared is called with every declaration of a function that is not
// its definition.
func (l *lexer) staticDeclared(d *Declarator) {
	s := &l.inline.static
	if s.last == nil {
		s.last, s.local = map[string]srcPos{}, map[*lexScope]map[string]bool{}
	}
	s.last[d.Name] = d.pos
	if !l.atFileScope() {
		scope := l.inner()
		if s.local[scope] == nil {
			s.local[scope] = map[string]bool{}
		}
		s.local[scope][d.Name] = true
	}
}

// hiddenInFunction reports whether name is that of a variable, a parameter, a
// type or a constant where the lexer is, and not that of a function or an
// object of the file.
func (l *lexer) hiddenInFunction(name string) bool {
	for _, s := range l.scope.scopes[1:] {
		if s.names[name] != 0 && !l.inline.static.local[s][name] {
			return true
		}
	}
	return false
}

// staticUse is called with every identifier that is an expression.
func (l *lexer) staticUse(name string) {
	if k := l.linkage[name]; k != nil && k.internal && !l.inline.defined[name] && !l.hiddenInFunction(name) {
		l.inline.static.uses = append(l.inline.static.uses, name)
	}
}

// operandMark is called with every keyword tok that the lexer returns. For an
// operator whose operand may not be evaluated, the value of the token is the
// number of uses before the operand.
func (l *lexer) operandMark(tok int, lval *yySymType) {
	if tok == SIZEOF || tok == ALIGNOF || tok == TYPEOF {
		lval.ival = len(l.inline.static.uses)
	}
}

// notEvaluated is called when the parser has the operand of such an operator
// and the operand is not evaluated; mark is the value of the operator's
// token. The uses in the operand are none.
func (l *lexer) notEvaluated(mark int) {
	if s := &l.inline.static; mark < len(s.uses) {
		s.uses = s.uses[:mark]
	}
}

// staticUnit is called at the end of the translation unit with its
// declarations.
func (l *lexer) staticUnit(decls []*Node) {
	s := &l.inline.static
	settled := map[string]bool{} // reported, or the name of another symbol
	for _, n := range decls {
		if n.Kind == KindFunDecl && n.AliasTarget != "" {
			settled[n.Name] = true
		}
	}
	for _, name := range s.uses {
		if !settled[name] && !l.inline.defined[name] {
			settled[name] = true
			l.reportAnywhere(s.last[name], fmt.Sprintf("'%s' used but never defined", name))
		}
	}
}

// reportAnywhere reports msg at pos as GCC reports what it finds when the file
// ends: a warning, an error with -pedantic-errors, in a system header too.
func (l *lexer) reportAnywhere(pos srcPos, msg string) {
	if !inSystemHeader(pos.file, pos.line) {
		l.inlinePedwarn(pos, msg)
		return
	}
	defer func(at srcPos) { l.srcPos = at }(l.srcPos)
	l.srcPos = pos
	if pedanticErrors && warnOpts.pedanticError("") {
		l.Error(msg)
		return
	}
	line, isError := warnOpts.diagnostic("", "", l.prefix(), msg, l.usedIn())
	if line != "" {
		fmt.Fprintln(os.Stderr, line)
	}
	if isError {
		l.errors++
	}
}
