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

// typeofName is the same with a type name. The sizes of variable length arrays
// in it are computed once, by the first declarator.
func typeofName(tn *TypeName, unqual bool) specifier {
	ct := tn.CT
	if unqual {
		ct = typeofUnqual(ct)
	}
	return func(ds *DeclSpec) {
		typeSpecifier(ct)(ds)
		ds.sizes = tn.sizes
	}
}

func typeofUnqual(ct *CType) *CType {
	if ct.Kind == TypeIntArray {
		return ct
	}
	return unqualified(ct)
}
