package main

import "slices"

// inlinegnu.go: what may follow a definition that is "extern inline" in GNU
// C90, or has the attribute gnu_inline. Such a definition is only there to be
// inlined, and GCC lets another declaration of the name take its place:
//
//	extern inline int f(void) { return 0; }
//	int f(void) { return 1; }               the definition for every file
//
//	extern inline int f(void) { return 0; }
//	static int f(void) { return 1; }        another function, of this file
//
// In the second case the static declaration "silently overrides" the first
// one, in GCC's words: the function has internal linkage from there on, as if
// nothing had been declared before, and the calls before it are calls of it
// too. If no definition follows the static declaration, the function has
// none. Two definitions that are both "extern inline" are a redefinition, as
// are two inline definitions in C99 (declareFunc, semcheck.go).
//
// The definition that is overridden stays in the program under another name,
// so that it is checked like any other, and is not emitted: nothing calls it.
// What it declared stays too: every such definition comes with a declaration
// of the function before it (inlineDeclared), which the calls between the two
// definitions see.

// overridden is the suffix of that name.
const overridden = ".overridden"

// inlineOverride is called with every declaration of a function of the file,
// before its linkage is noted; defines: it is a definition.
func (l *lexer) inlineOverride(ds *DeclSpec, d *Declarator, defines bool) {
	in := &l.inline
	at, stands := in.gnuDefined[d.Name]
	switch {
	case stands && ds.IsStatic:
		in.overridden = append(in.overridden, at)
		delete(in.gnuDefined, d.Name)
		delete(in.defined, d.Name)
		delete(l.linkage, d.Name)
	case stands && defines:
		delete(in.gnuDefined, d.Name) // the definition for every file, or a redefinition
	}
	if k := l.linkage[d.Name]; defines && ds.IsInline && ds.IsExtern && !ds.IsStatic && (k == nil || !k.internal) && l.gnuInlineHere(ds, d.Name) && !stands {
		if in.gnuDefined == nil {
			in.gnuDefined = make(map[string]srcPos)
		}
		in.gnuDefined[d.Name] = d.pos
	}
}

// gnuInlineHere reports whether inline has the meaning of GNU C90 in the
// declaration of the function name that is being read: by -std, by the
// attribute gnu_inline of an earlier declaration, or by that of this one,
// which is applied when the declaration is complete. The attributes of a
// definition are those of the frame around its body if the brace has been
// read.
//
// The attribute says something in a declaration that says inline, and is
// ignored in any other: "__attribute__((gnu_inline)) int f(void) { ... }"
// defines an ordinary function, and does not change a later inline of f.
func (l *lexer) gnuInlineHere(ds *DeclSpec, name string) bool {
	return l.gnuInline(name) || ds.IsInline && l.hasPending(attrGNUInline)
}

// hasPending reports whether the declaration that is being read has an
// attribute of the kind k that has not been applied yet.
func (l *lexer) hasPending(k attrKind) bool {
	pending := l.frame.attrs
	if n := len(l.frames); len(pending) == 0 && n > 0 && l.inline.defining {
		pending = l.frames[n-1].attrs
	}
	return slices.ContainsFunc(pending, func(a declAttr) bool { return a.kind == k })
}

// gnuLinkage is what the inline declarations of a function in the file say
// about the attribute gnu_inline.
type gnuLinkage struct {
	with, without bool // one has it, one has it not
	external      bool // one makes the definition, where inline is that of GNU C90, one for every file
}

// noteGNUInline is called with every declaration of a function of the file;
// gnu: inline has the meaning of GNU C90 in it. In gcc either all that say
// inline have the attribute, or none.
func (l *lexer) noteGNUInline(k *linkage, ds *DeclSpec, name string, gnu bool) {
	if !ds.IsInline {
		return
	}
	g := &k.gnu
	if ds.IsStatic && !k.internal {
		*g = gnuLinkage{} // another function: inlineOverride
	}
	if !l.hasPending(attrCopy) {
		has := l.hasPending(attrGNUInline)
		if has && g.without || !has && g.with {
			l.Error("'gnu_inline' attribute present on '" + name + "' but not here")
			*g = gnuLinkage{}
		}
		g.with, g.without = g.with || has, g.without || !has
	}
	g.external = g.external || gnu && !ds.IsExtern
}

// inlineDeclared is called with a function definition n when its body has
// been read. It returns n, after a declaration of the function if the
// definition is one that may be overridden.
func (l *lexer) inlineDeclared(n *Node) []*Node {
	if at, stands := l.inline.gnuDefined[n.Name]; !stands || at != n.Pos || n.Fn == nil {
		return []*Node{n}
	}
	d := *n
	d.IsExtern, d.InlineOnly = true, false
	d.Children, d.Init, d.Cleanup = n.Fn.paramNodes(), nil, nil
	return []*Node{&d, n}
}

// inlineOverridden renames, at the end of the translation unit, the
// definitions that were overridden.
func (l *lexer) inlineOverridden(decls []*Node) {
	for _, at := range l.inline.overridden {
		for _, n := range decls {
			if n.Kind == KindFunDecl && !n.IsExtern && n.InlineOnly && n.Pos == at {
				n.Name += overridden
			}
		}
	}
}
