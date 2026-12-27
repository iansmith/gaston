package main

import "slices"

// selfinit.go: the scope of a declared name begins in front of its own
// initializer (C11 6.2.1p7). The parser folds the bounds and the sizes in there,
// so it needs the type of the name before the declaration is complete.

// beginInit begins the initializer of d. Its array sizes are computed in front
// of it: see beginPart.
func (l *lexer) beginInit(ds *DeclSpec, d *Declarator) {
	l.beginPart()
	hides := l.sym.globals[d.Name]
	if l.atFileScope() && hides != nil {
		return // the same object, or an error
	}
	ct := l.plainDeclType(ds, d)
	if ct == nil {
		return
	}
	e := &symEntry{name: d.Name, typ: ct.Kind, ct: ct, isGlobal: l.atFileScope(), isStatic: ds.IsStatic}
	e.decl = ctNode(KindVarDecl, ct, d.Name)
	e.decl.IsStatic, e.decl.Constexpr = ds.IsStatic, ds.constexprs > 0
	d.own, d.hides, d.as = e, hides, e
	l.sym.globals[d.Name] = e
}

// endInit ends the initializer init of d. declare makes the name known for good.
func (l *lexer) endInit(d *Declarator, init *Node) {
	d.Init, d.initDefs = init, l.endPart()
	switch {
	case d.own == nil:
	case d.hides != nil:
		l.sym.globals[d.Name] = d.hides
	default:
		delete(l.sym.globals, d.Name)
	}
}

// plainDeclType returns the type of an object that d declares, or nil for one
// that declare has to work out: with typeof or an attribute that changes the
// type, or an array whose bound the initializer tells or that is not constant.
func (l *lexer) plainDeclType(ds *DeclSpec, d *Declarator) *CType {
	attrs := ds.attrs
	attrs.add(d.attrs)
	if ds.IsTypedef || ds.IsExtern || ds.isAuto || ds.BaseType.Kind == TypeTypeof || attrs.mode != 0 || len(d.groups) > 0 {
		return nil
	}
	ct := ds.BaseType
	for i := len(d.derivs) - 1; i >= 0; i-- {
		switch dv := d.derivs[i]; {
		case dv.kind == TypePtr && dv.vector == 0:
			ct = alignedType(qualified(pointerTo(ct), dv.quals), dv.align)
		case dv.kind == TypeIntArray && dv.bound != nil:
			n, why := l.foldAgain(dv.bound)
			if why != "" || l.lax != "" || n < 0 || l.incomplete(ct) != "" || isVLA(ct) {
				return nil
			}
			ct = arrayCType(ct, n)
		default:
			return nil
		}
	}
	if l.incomplete(ct) != "" {
		return nil
	}
	return ct
}

// usesName reports whether the definitions of array sizes in defs use the
// object or function name.
func usesName(defs []*Node, name string) bool {
	return slices.ContainsFunc(defs, func(n *Node) bool {
		return n != nil && n.Kind != KindStructDef && (n.Kind != KindVarDecl && n.Name == name || usesName(n.Children, name))
	})
}

// selfSizes returns the definitions of array sizes that the initializer of the
// variable n needs and that use n itself: they are evaluated when n exists.
func selfSizes(n *Node) []*Node {
	if n.Kind != KindVarDecl || len(n.Children) < 2 {
		return nil
	}
	return n.Children[1:]
}
