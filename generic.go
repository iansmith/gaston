package main

// generic.go: generic selection (C11 6.5.1.1).

// assocType checks the type name of a generic association: a complete object
// type that is not variably modified.
func (l *lexer) assocType(tn *TypeName) *TypeName {
	switch why := l.incomplete(tn.CT); {
	case tn.CT.IsFuncType:
		l.Error("_Generic association has a function type")
	case why != "":
		l.Error("_Generic association has an incomplete type: " + why)
	case len(tn.sizes) > 0 || variablyModified(tn.CT, l.sym.structDefs):
		l.Error("_Generic association has a variable length type")
	}
	return tn
}

// selectGeneric returns the expression that the generic selection n stands
// for: that of the association whose type is compatible with the type of the
// controlling expression after lvalue conversion, else that of "default". The
// controlling expression, already checked, is not evaluated.
func (st *symTable) selectGeneric(n *Node, errs *[]string) *Node {
	ctrl := controllingType(n.Children[0])
	var match, deflt *Node
	var types []*CType
	for _, assoc := range n.Children[1:] {
		if assoc.Name == "default" {
			if deflt != nil {
				*errs = append(*errs, "_Generic has two default associations")
			}
			deflt = assoc
			continue
		}
		resolveTypeof(assoc, st, errs)
		ct := typeOf(assoc)
		for _, other := range types {
			if compatible(ct, other) {
				*errs = append(*errs, "_Generic specifies two compatible types")
				break
			}
		}
		types = append(types, ct)
		if match == nil && ctrl != nil && compatible(ct, ctrl) {
			match = assoc
		}
	}
	if match == nil {
		match = deflt
	}
	if match == nil {
		*errs = append(*errs, "_Generic: the type of the controlling expression is not compatible with any association")
		return nil
	}
	return match.Children[0]
}

// controllingType returns the type by which _Generic selects for the
// controlling expression n, nil if no type name denotes it. It is the type of
// the value of n: without qualifiers, an array or a function as a pointer
// (C11 6.5.1.1p2 as amended by DR 481).
//
// A bit-field narrower than its declared type has, as in GCC, a type of its
// own width: the standard type of that many bits if there is one (a long long
// of 32 bits is an int, an unsigned long of 8 an unsigned char), and otherwise
// a type that only "default" can stand for.
func controllingType(n *Node) *CType {
	ct := unqualified(decay(typeOf(n)))
	if n.BitWidth == 0 || n.Type == TypeBool || !isIntegerType(n.Type) || n.BitWidth == intBits(n.Type) {
		return ct
	}
	kind, ok := map[int][2]TypeKind{
		8:  {TypeSignedChar, TypeUnsignedChar},
		16: {TypeShort, TypeUnsignedShort},
		32: {TypeInt, TypeUnsignedInt},
		64: {TypeLong, TypeUnsignedLong},
	}[n.BitWidth]
	if !ok {
		return nil
	}
	if isUnsignedType(n.Type) {
		return leafCType(kind[1])
	}
	return leafCType(kind[0])
}
