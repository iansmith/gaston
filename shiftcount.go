package main

// shiftcount.go: -Wshift-count-overflow and -Wshift-count-negative, which are
// on by default: a constant shift count that no shift of the type can have.

func init() {
	warningClasses = append([]struct{ text, class string }{
		{"shift count >= width of type", "shift-count-overflow"},
		{"shift count is negative", "shift-count-negative"},
	}, warningClasses...)
}

// shiftCounts calls say for the shifts in n that have such a count, with the
// node that has the position. Like GCC it says nothing of operands that are not
// evaluated, but does of statements that are not reached.
func (st *symTable) shiftCounts(n *Node, say func(at srcPos, msg string)) {
	at := srcPos{}
	var visit func(n *Node)
	known := func(cond *Node, is bool) bool {
		v, ok := st.evalConst(cond)
		return ok && !v.isFP && !v.cplx && !v.isAddr() && (v.ival != 0 || v.hi != 0) == is
	}
	visit = func(n *Node) {
		if n == nil {
			return
		}
		defer func(outer srcPos) { at = outer }(at)
		if n.Pos.line > 0 {
			at = n.Pos
		}
		children := n.Children
		switch n.Kind {
		case KindSizeof, KindAlignof, KindTypesCompatible, KindTypeName, KindGeneric:
			return
		case KindLogAnd, KindLogOr:
			if known(children[0], n.Kind == KindLogOr) {
				children = children[:1]
			}
		case KindTernary:
			if known(children[0], true) {
				children = children[:2]
			} else if known(children[0], false) {
				children = []*Node{children[0], children[2]}
			}
		case KindBinOp, KindCompoundAssign:
			if msg := st.shiftCount(n); msg != "" {
				say(at, msg)
			}
		}
		if n.Init != nil {
			// The children have the initializer as it was written.
			for i := range n.Init.Leaves {
				visit(n.Init.Leaves[i].Expr)
			}
			return
		}
		for _, c := range children {
			visit(c)
		}
	}
	visit(n)
}

// shiftCount returns what is wrong with the count of n, "" if n is no shift or
// nothing is.
func (st *symTable) shiftCount(n *Node) string {
	var which string
	switch n.Op {
	case "<<", "<<=":
		which = "left"
	case ">>", ">>=":
		which = "right"
	default:
		return ""
	}
	if len(n.Children) < 2 || n.Children[1] == nil || !isIntegerType(n.Children[0].Type) || !isIntegerType(n.Children[1].Type) {
		return ""
	}
	count, ok := st.evalConst(n.Children[1])
	if !ok || count.isFP || count.cplx || count.isAddr() {
		return ""
	}
	c := intValue(count, n.Children[1].Type)
	switch bits := intBits(promoted(n.Children[0]).kind); {
	case c.Sign() < 0:
		return which + " shift count is negative"
	case !c.IsInt64() || c.Int64() >= int64(bits):
		return which + " shift count >= width of type"
	}
	return ""
}

// warnShifts gives the warnings for n, a function or an initializer.
func (st *symTable) warnShifts(n *Node) {
	defer func(at srcPos) { st.pos = at }(st.pos)
	st.shiftCounts(n, func(at srcPos, msg string) {
		if at.line > 0 {
			st.pos = at
		}
		st.warn(msg)
	})
}
