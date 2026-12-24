package main

// What a declaration in a block says of the type of an object or a function is
// known in that block alone. Its type there is the composite of the types of
// the declarations of it that are visible (C11 6.2.7p4):
//
//	extern int p[];
//	void f(void) { extern int p[3]; int n = sizeof p; }	// 12
//	int m = sizeof p;					// an error
//
// But all declarations have to agree (6.2.7p2), the ones in blocks that have
// ended too. So the symbol table keeps two types: the one that is visible, and
// the composite of all, "whole", for the comparison with the next declaration.
// This is what gcc does.

// allTypes returns the composite of the types of all declarations of e so far.
func (e *symEntry) allTypes() *CType {
	if e.whole != nil {
		return e.whole
	}
	return e.ct
}

// allTypes returns the composite of the types of all declarations of the
// function so far.
func (sig *FuncSig) allTypes() *FuncType {
	if sig.whole != nil {
		return sig.whole
	}
	return sig.typ
}

// fileType returns the type that the declarations at file scope give the
// object, nil if there is none.
func (e *symEntry) fileType() *CType {
	if e == nil || e.blockOnly {
		return nil
	}
	return e.ct
}

// seeType enters in e the type ct of the declaration n of an object, of which
// earlier is the entry so far, nil if n is the first declaration. n has its
// bound from its initializer if own is set.
func (st *symTable) seeType(e *symEntry, n *Node, ct *CType, earlier *symEntry, own bool) {
	see := func(before *CType) *CType {
		if own {
			return ct
		}
		return compositeType(ct, before)
	}
	e.ct = ct
	if earlier != nil {
		e.whole = see(earlier.allTypes())
	}
	if !n.BlockLinked {
		e.ct = see(earlier.fileType())
		return
	}
	here := ct
	switch {
	case n.Linked != nil:
		here = see(st.blockTypes[n.Linked])
	case !n.NoPrior:
		here = see(earlier.fileType())
	}
	if st.blockTypes == nil {
		st.blockTypes = make(map[*Node]*CType)
	}
	st.blockTypes[n] = here
	if before := earlier.fileType(); before != nil {
		e.ct = before
	} else if e.whole != nil {
		e.ct = e.whole
	}
}

// typeSeen returns the type of the object e where n names it.
func (st *symTable) typeSeen(n *Node, e *symEntry) *CType {
	if ct := st.blockTypes[n.Linked]; ct != nil {
		return ct
	}
	return e.ct
}

// checkTentative reports the tentative definitions "T a[];" that become an
// array of one element at the end of the file (C11 6.9.2p2), though a
// declaration in a block gives the array another bound.
func (st *symTable) checkTentative(decls []*Node, errs *[]string) {
	reported := make(map[string]bool)
	for _, n := range decls {
		if n.Kind != KindVarDecl || n.IsExtern || n.IsConst || reported[n.Name] {
			continue
		}
		e := st.globals[n.Name]
		if ct := e.fileType(); ct != nil && ct.Kind == TypeIntArray && ct.Len < 0 && ct.SizeVar == "" &&
			!compatible(e.allTypes(), arrayCType(ct.Pointee, 1)) {
			reported[n.Name] = true
			st.errorAt(n, errs, "type of array '%s' completed incompatibly with implicit initialization", n.Name)
		}
	}
}

// endFunc ends the scope of what a block declares of the function name.
// before is the declaration that was in scope in front of it, nil if none was.
func (st *symTable) endFunc(name string, before *FuncSig) {
	cur := st.funcs[name]
	switch {
	case cur == nil || cur == before:
	case before == nil:
		delete(st.funcs, name)
		if st.implicit.decls[name] == nil {
			ended := *cur
			ended.typ = cur.allTypes()
			st.outOfScope(name) // makes the map
			st.implicit.decls[name] = &outOfScope{sig: &ended, declared: true}
		}
	case !before.Predeclared:
		restored := *before
		restored.whole = cur.allTypes()
		st.funcs[name] = &restored
	}
}
