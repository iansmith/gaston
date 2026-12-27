package main

import (
	"fmt"
)

// inlinefn.go: what C99 asks of a function that is declared inline
// (C11 6.7.4), as GCC 13 reports it. Each is a pedwarn of no class: a warning
// that GCC gives without being asked, an error with -pedantic-errors.
//
//	inline int f(void);                    and no definition in the file:
//	    inline function 'f' declared but never defined
//	inline int f(void) { static int k; }   an inline definition, see below:
//	    'k' is static but declared in inline function 'f' which is not static
//	static int s; inline int f(void) { return s; }
//	    's' is static but used in inline function 'f' which is not static
//	inline int main(void)                  unless -ffreestanding (freestanding, oldpp.go):
//	    cannot inline function 'main'
//	void f(inline int a);
//	    parameter 'a' declared 'inline'
//
// An inline definition is one that does not define the function for other
// files: funcLinkage (globals.go) has the rule, which depends on all the
// declarations of the function in the file, so GCC and gaston speak of the
// statics when the file ends.

// inlineState is what the lexer knows of the inline functions of the file.
type inlineState struct {
	funcs   map[string]*inlineFunc
	defined map[string]bool // the functions that the file defines
	order   []string        // the names in funcs, as they came
	current *inlineFunc     // the definition whose body is being read, if it may be an inline definition
	statics []inlineStatic  // in such bodies
	static  staticFuncs     // staticfn.go

	gnuDefined map[string]srcPos // the functions with a GNU "extern inline" definition that stands, and where it is
	overridden []srcPos          // those of such definitions that a static declaration overrode: inlinegnu.go
	defining   bool              // inlineFunction is called with a definition
}

// inlineFunc is a function with a declaration that says inline.
type inlineFunc struct {
	pos    srcPos // of its last declaration
	extern bool   // the definition says extern
	// A declaration that says static followed declarations, without a
	// definition, that made it an inline function with external linkage. GCC
	// takes that one for another function, which leaves this one without a
	// definition.
	replaced bool
}

// inlineStatic is an identifier with static storage or internal linkage that
// the body of an inline function declares or uses.
type inlineStatic struct {
	pos      srcPos
	name     string
	fn       string
	declared bool // declared there; else used
}

// inlineDeclares is called with every declaration that is not of a parameter
// or a member, before it is noted.
func (l *lexer) inlineDeclares(ds *DeclSpec, d *Declarator, ct *CType) {
	l.renameDeclared(ds, d, ct)
	l.mainDeclared(ds, d, ct)
	if ds.IsTypedef || ct == nil {
		return
	}
	if !ct.IsFuncType {
		// C11 6.7.4p3: no modifiable object with static storage duration.
		if fn := l.inline.current; fn != nil && ds.IsStatic && !l.atFileScope() && !readOnly(ct) {
			l.inline.statics = append(l.inline.statics, inlineStatic{pos: d.pos, name: d.Name, fn: l.function, declared: true})
		}
		return
	}
	if ds.declaresNested(ct, l.inBlock()) {
		return
	}
	l.staticDeclared(d)
	// A declaration in a block declares the function of the file if it says
	// extern.
	l.inlineFunction(ds, d, l.atFileScope() || ds.IsExtern)
}

// inlineFunction is called with every declaration of a function; ofFile: it
// declares the function of that name that the file has. It returns what is
// known of the function if a declaration of it says inline.
func (l *lexer) inlineFunction(ds *DeclSpec, d *Declarator, ofFile bool) *inlineFunc {
	if ofFile {
		l.inlineOverride(ds, d, l.inline.defining)
	}
	fn, k := l.inline.funcs[d.Name], l.linkage[d.Name]
	if fn != nil && ofFile && ds.IsStatic && !l.inline.defined[d.Name] && k != nil && !k.internal && !k.external && !l.gnuInline(d.Name) {
		fn.replaced = true
	}
	if fn != nil && ofFile && !fn.replaced {
		fn.pos = d.pos // GCC names the last declaration
	}
	if !ds.IsInline || fn != nil && fn.replaced {
		return fn
	}
	if d.Name == "main" && !freestanding {
		l.inlinePedwarn(d.pos, "cannot inline function 'main'")
	}
	if !ofFile {
		return fn
	}
	if fn == nil {
		if l.inline.funcs == nil {
			l.inline.funcs = make(map[string]*inlineFunc)
		}
		fn = &inlineFunc{}
		l.inline.funcs[d.Name] = fn
		l.inline.order = append(l.inline.order, d.Name)
	}
	fn.pos = d.pos
	return fn
}

// readOnly reports whether an object of type ct cannot be modified: it is
// const, or an array of such.
func readOnly(ct *CType) bool {
	for ct.Kind == TypeIntArray && ct.Pointee != nil {
		ct = ct.Pointee
	}
	return ct.Const
}

// inlineDefinition is called with a function definition, before its body.
func (l *lexer) inlineDefinition(ds *DeclSpec, d *Declarator) {
	l.inline.current = nil
	if l.inline.defined == nil {
		l.inline.defined = make(map[string]bool)
	}
	l.inline.defining = true
	fn := l.inlineFunction(ds, d, true)
	l.inline.defining = false
	l.inline.defined[d.Name] = true
	if fn == nil {
		return // no declaration of it says inline
	}
	// GCC does not take main for an inline function at all.
	if ds.IsInline && !ds.IsStatic && (d.Name != "main" || freestanding) {
		fn.extern = ds.IsExtern
		l.inline.current = fn
	}
}

// inlineEnd is called at the end of a function definition.
func (l *lexer) inlineEnd() { l.inline.current = nil }

// inlineUse is called with every identifier that is an expression.
func (l *lexer) inlineUse(name string, pos srcPos) {
	l.staticUse(name)
	if l.inline.current == nil || l.atFileScope() || l.hiddenInFunction(name) {
		return
	}
	// C11 6.7.4p3: no reference to an identifier with internal linkage.
	k, e := l.linkage[name], l.sym.globals[name]
	if k != nil && k.internal || e != nil && e.isGlobal && e.isStatic {
		l.inline.statics = append(l.inline.statics, inlineStatic{pos: pos, name: name, fn: l.function})
	}
}

// inlineParam is called with every parameter.
func (l *lexer) inlineParam(ds *DeclSpec, d *Declarator) {
	if ds.IsInline {
		name := d.Name
		if name == "" {
			name = "({anonymous})"
		}
		l.inlinePedwarn(d.pos, fmt.Sprintf("parameter '%s' declared 'inline'", name))
	}
}

// inlineDefinitionOnly reports whether the definition of name, which says
// inline, is an inline definition, now that the file has been read.
func (l *lexer) inlineDefinitionOnly(name string, fn *inlineFunc) bool {
	k := l.linkage[name]
	if k == nil || k.internal {
		return false
	}
	if l.gnuInline(name) {
		return fn.extern
	}
	return !k.external
}

// gnuInline reports whether inline has for the function name the meaning
// that it has in GNU C90.
func (l *lexer) gnuInline(name string) bool {
	s := l.symAttrs[name]
	return cStd.gnuInline() || s != nil && s.GNUInline
}

// inlineUnit is called at the end of the translation unit with its
// declarations.
func (l *lexer) inlineUnit(decls []*Node) {
	l.inlineOverridden(decls)
	defer l.staticUnit(decls)
	for _, st := range l.inline.statics {
		fn := l.inline.funcs[st.fn]
		switch {
		case fn == nil || !l.inlineDefinitionOnly(st.fn, fn):
		case st.declared:
			l.inlinePedwarn(st.pos, fmt.Sprintf("'%s' is static but declared in inline function '%s' which is not static", st.name, st.fn))
		default:
			l.inlinePedwarn(st.pos, fmt.Sprintf("'%s' is static but used in inline function '%s' which is not static", st.name, st.fn))
		}
	}
	// C11 6.7.4p7: a function with external linkage that is declared inline
	// is defined in the same translation unit.
	for _, name := range l.inline.order {
		fn, k := l.inline.funcs[name], l.linkage[name]
		if fn.replaced || !l.inline.defined[name] && (k == nil || !k.internal) && !l.gnuInline(name) {
			l.inlineUndefined(fn.pos, name)
		}
	}
}

// inlinePedwarn reports msg at pos, unless that is in a system header. What has
// no name has no place of its own.
func (l *lexer) inlinePedwarn(pos srcPos, msg string) {
	if pos.file == "" {
		pos = l.srcPos
	}
	if !inSystemHeader(pos.file, pos.line) {
		defer func(at srcPos) { l.srcPos = at }(l.srcPos)
		l.srcPos = pos
		l.pedantic(msg)
	}
}

// inlineUndefined reports at pos, when the file ends, that the function name
// has no definition. GCC does so for a declaration of a system header too: the
// end of the file is the program's.
func (l *lexer) inlineUndefined(pos srcPos, name string) {
	l.reportAnywhere(pos, fmt.Sprintf("inline function '%s' declared but never defined", name))
}
