package main

// strictproto.go: -Wstrict-prototypes, which no other option asks for: a
// function declarator with "()" anywhere in a declaration or a type name, and
// a definition that tells no types of the parameters, "int f() { }" or "int
// f(a) int a; { }", unless a prototype came before it. In C2X "()" is a
// prototype.

const (
	strictPrototypes = "strict-prototypes"
	notPrototype     = "function declaration isn't a prototype"
)

func init() {
	warningClasses = append([]struct{ text, class string }{{notPrototype, strictPrototypes}}, warningClasses...)
	offByDefault[strictPrototypes] = nil
}

// warnNotPrototype gives the warning at pos.
func (l *lexer) warnNotPrototype(pos srcPos) {
	if warnOpts.enabled(strictPrototypes) && !l.sym.isLibrary && !inSystemHeader(pos.file, pos.line) {
		l.at(pos, func() { l.warn(notPrototype) })
	}
}

// strictDeclarator reports the derivation dv, of a function, if it is "()". GCC
// does so behind the declarator that has it.
func (l *lexer) strictDeclarator(dv derivation) {
	switch {
	case !dv.empty:
	case l.inTypeName:
		l.unproto++
	default:
		l.strictHere(1)
	}
}

// strictHere gives n warnings where the parser is.
func (l *lexer) strictHere(n int) {
	pos := l.srcPos
	for pos.call != nil {
		pos = pos.call.pos // the use of the macro
	}
	for ; n > 0; n-- {
		l.warnNotPrototype(pos)
	}
}

// castName is plainType for a cast of the operand e. GCC says nothing of the
// prototypes missing in it if that is an integer constant: "((void (*)())0)".
func (l *lexer) castName(tn *TypeName, e *Node) *TypeName {
	if tn.unproto > 0 {
		if _, constant := l.tryConstInt(e); constant {
			tn.unproto = 0
		}
	}
	return l.plainType(tn, "a cast")
}

// strictDefinition is called with the declarator of a function definition
// before the function is known. Its own "()" is reported with the name.
func (l *lexer) strictDefinition(d *Declarator) {
	if len(d.derivs) == 0 || d.derivs[0].kind != TypeFuncPtr {
		return
	}
	dv := &d.derivs[0]
	noTypes := dv.empty || len(dv.names) > 0 || dv.old
	dv.empty = false
	if sig := l.sym.funcs[d.Name]; noTypes && (sig == nil || sig.NoProto || sig.Predeclared) {
		l.warnNotPrototype(d.pos)
	}
}
