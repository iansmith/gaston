package main

// typeofunqual.go: typeof_unqual, a keyword of C2X. It is typeof without the
// qualifiers of the type, _Atomic among them. The elements of an array keep
// theirs, as with GCC 13.

// typeofOperand is typeof with an expression, or typeof_unqual if unqual is
// set.
func typeofOperand(expr *Node, unqual bool) specifier {
	expr.Unqual = unqual
	return typeSpecifier(&CType{Kind: TypeTypeof, TypeofExpr: expr})
}

// typeofName is the same with a type name. The sizes of the variable length
// arrays in it belong to the declaration, whose first declarator has them.
func typeofName(tn *TypeName, unqual bool) specifier {
	ct := tn.CT
	if unqual {
		ct = typeofUnqual(ct)
	}
	set := typeSpecifier(ct)
	return func(ds *DeclSpec) {
		set(ds)
		ds.sizes = append(ds.sizes, tn.sizes...)
	}
}

// vaArg is va_arg(list, type).
func (l *lexer) vaArg(pos srcPos, list *Node, tn *TypeName) *Node {
	if isVLA(tn.CT) {
		l.fixedType(tn)
	}
	n := l.sizedType(tn, "va_arg").node(KindVAArg)
	n.Pos, n.Children = pos, []*Node{list}
	return l.withSizes(tn, n)
}

func typeofUnqual(ct *CType) *CType {
	if ct.Kind == TypeIntArray {
		return ct
	}
	return unqualified(ct)
}
