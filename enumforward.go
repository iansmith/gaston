// enumforward.go — an enum that is referred to before it is defined (GNU C).
//
// Such an enum is incomplete, which a CType says with the kind void, until
// the "}" of its definition. The parser completes the type in place there, so
// everything that was declared with it has the complete type from then on.
// semCheck runs when the whole file is parsed and would see the type complete
// everywhere; it checks the file in its order, so it makes these enums
// incomplete again (forget) and completes each when it comes to the node
// KindEnumDef that the parser left where the definition is (define). What is
// in front of that node sees an incomplete type, as in gcc:
//
//	enum e *p;
//	int f(void) { return *p; }   // invalid use of undefined type 'enum e'
//	enum e { A };
//	int g(void) { return *p; }

package main

// forwardEnums is what semCheck knows of the enums that were referred to
// before they were defined.
type forwardEnums struct {
	kinds map[*CType]TypeKind // each with the kind that its definition gives it
	decls []*Node             // objects declared with one that is still incomplete
}

// setEnumKind gives the enum ct, which was referred to before its definition,
// and the copies of it the kind.
func (ct *CType) setEnumKind(kind TypeKind) {
	ct.Kind = kind
	if ct.variants != nil {
		for _, v := range *ct.variants {
			v.Kind = kind
		}
	}
}

// copied is called for the copy ct of a type. If that is an enum which may be
// completed or forgotten yet, the copy goes with it.
func (ct *CType) copied() *CType {
	if ct.variants != nil {
		*ct.variants = append(*ct.variants, ct)
	}
	return ct
}

// completeForward is called at the end of the definition of the enum ct that
// was referred to before, with its kind set.
func (l *lexer) completeForward(ct *CType) {
	ct.setEnumKind(ct.Kind)
	l.forwardEnums = append(l.forwardEnums, ct)
	l.addPending(&Node{Pos: l.tokPos, Kind: KindEnumDef, CT: ct})
}

// forget makes the enums incomplete, as each was in front of its definition,
// and returns the function that completes them all again.
func (f *forwardEnums) forget(enums []*CType) (restore func()) {
	f.kinds = make(map[*CType]TypeKind)
	for _, ct := range enums {
		f.kinds[ct] = ct.Kind
		ct.setEnumKind(TypeVoid)
	}
	return func() {
		for ct, kind := range f.kinds {
			ct.setEnumKind(kind)
		}
	}
}

// declared notes the file-scope object n if it has the type of an enum that
// is incomplete: n gets its type when the enum is defined.
func (f *forwardEnums) declared(n *Node) {
	if n.CT != nil && n.CT.Kind == TypeVoid && n.CT.Enum != "" {
		f.decls = append(f.decls, n)
	}
}

// define is called at the definition of the enum ct. The objects that were
// declared with it have a type from here on: no object has type void.
func (st *symTable) defineEnum(ct *CType) {
	f := &st.forward
	if kind, ok := f.kinds[ct]; ok {
		ct.setEnumKind(kind)
	}
	var left []*Node
	for _, n := range f.decls {
		if n.CT.Kind == TypeVoid {
			left = append(left, n)
			continue
		}
		setDeclType(n, n.CT)
		if e := st.globals[n.Name]; e != nil && e.typ == TypeVoid {
			e.typ, e.ct, e.whole = n.Type, typeOf(n), nil
		}
	}
	f.decls = left
}
