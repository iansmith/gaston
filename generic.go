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
	case len(tn.sizes) > 0:
		l.Error("_Generic association has a variable length type")
	}
	return tn
}

// selectGeneric returns the expression that the generic selection n stands
// for: that of the association whose type is compatible with the type of the
// controlling expression after lvalue conversion, else that of "default". The
// controlling expression, already checked, is not evaluated.
func (st *symTable) selectGeneric(n *Node, errs *[]string) *Node {
	ctrl := unqualified(decay(typeOf(n.Children[0])))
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
		if match == nil && compatible(ct, ctrl) {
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
