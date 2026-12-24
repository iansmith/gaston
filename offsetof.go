package main

// offsetof.go: __builtin_offsetof(type, member-designator) as a builtin of the
// compiler, so that the type may have a comma and the result is an integer
// constant expression. The designator names a member of the type, then members
// of it and elements of arrays: "in[2].a". An index need not be constant.
//
// The expression is the address of that part of an object at address 0, cast
// to unsigned long, which is what offsetof is in many a <stddef.h>: the checks
// of member accesses and the code for them serve here too.

// offsetofOp is the Op of that cast.
const offsetofOp = "offsetof"

// offsetofBase is the object at address 0.
func (l *lexer) offsetofBase(pos srcPos, tn *TypeName) *Node {
	zero := ctNode(KindCast, ptrCType(l.fixedType(tn).CT), "")
	zero.Pos, zero.Children = pos, []*Node{{Pos: pos, Kind: KindNum, Type: TypeInt}}
	return &Node{Pos: pos, Kind: KindDeref, Children: []*Node{zero}}
}

// memberNode is "base.name".
func memberNode(pos srcPos, base *Node, name string) *Node {
	return &Node{Pos: pos, Kind: KindFieldAccess, Op: ".", Name: name, Children: []*Node{base}}
}

// offsetofNode is the builtin applied to part, a part of the object.
func offsetofNode(pos srcPos, part *Node) *Node {
	addr := &Node{Pos: pos, Kind: KindAddrOf, Children: []*Node{part}}
	return &Node{Pos: pos, Kind: KindCast, Op: offsetofOp, Type: TypeUnsignedLong, Children: []*Node{addr}}
}

// checkOffsetof checks the builtin n, and makes it a number if it is constant.
func (st *symTable) checkOffsetof(n *Node, errs *[]string) TypeKind {
	nerr := len(*errs)
	addr := n.Children[0]
	checkExpr(addr, st, errs)
	if len(*errs) > nerr {
		return n.Type
	}
	for part := addr.Children[0]; len(part.Children) > 0; part = part.Children[0] {
		if part.Kind == KindIndexExpr && typeOf(part.Children[0]).Kind != TypeIntArray {
			*errs = append(*errs, "cannot apply 'offsetof' to a non constant address")
			return n.Type
		}
	}
	defer func(old bool) { st.noAddrs = old }(st.noAddrs)
	st.noAddrs = false
	if v, ok := st.evalConst(addr); ok && !v.isAddr() {
		*n = Node{Pos: n.Pos, Kind: KindNum, Val: int(v.ival), Type: TypeUnsignedLong}
	}
	return TypeUnsignedLong
}
