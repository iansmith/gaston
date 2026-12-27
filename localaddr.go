package main

// localaddr.go: GCC's default warning for a function that returns the address
// of one of its own objects, which end with the call. The expression is looked
// at as GCC does it, through conversions, sums and differences, down to the
// object or label named: not into the arms of a condition that the program
// evaluates, a comma operator with an effect, or the value of a variable.

// warnReturnedAddress is called with the checked expression e that a function
// returning the type to returns.
func (st *symTable) warnReturnedAddress(to *CType, e *Node) {
	if to.Kind != TypePtr && to.Kind != TypeFuncPtr {
		return
	}
	switch st.localAddress(e) {
	case KindVar:
		st.warnValue(e, "function returns address of local variable")
	case KindLabelAddr:
		st.warnValue(e, "function returns address of label")
	}
}

// localAddress returns KindVar if the value of e is the address of a part of
// an automatic variable or a parameter, KindLabelAddr if it is that of a
// label, else 0.
func (st *symTable) localAddress(e *Node) NodeKind {
	isAddress := func(n *Node) bool { return isPtrType(n.Type) || n.Type == TypeIntArray }
	if e.Type == TypeIntArray {
		return st.localObject(e, true) // its first element
	}
	switch e.Kind {
	case KindLabelAddr:
		if st.nest != nil && st.nest.outer[e.Name] != nil {
			return 0
		}
		return KindLabelAddr
	case KindAddrOf:
		return st.localObject(e.Children[0], true)
	case KindCast:
		return st.localAddress(e.Children[0])
	case KindBinOp:
		left, right := e.Children[0], e.Children[1]
		switch {
		case e.Op == "+" && isAddress(right):
			return st.localAddress(right)
		case e.Op == "+", e.Op == "-" && !isAddress(right):
			return st.localAddress(left)
		}
	case KindCommaExpr:
		if _, constant := st.evalConst(e.Children[0]); constant {
			return st.localAddress(e.Children[1])
		}
	case KindTernary:
		if v, ok := st.evalConst(e.Children[0]); ok && !v.weak {
			if v.isTrue() {
				return st.localAddress(e.Children[1])
			}
			return st.localAddress(e.Children[2])
		}
	case KindStmtExpr:
		if len(e.Children) == 1 && e.Children[0].Kind == KindExprStmt && len(e.Children[0].Children) == 1 {
			return st.localAddress(e.Children[0].Children[0])
		}
	}
	return 0
}

// localObject is localAddress for the address of the lvalue n, or if whole is
// false of a part of it. GCC sees that p[i] and *p have the address of p, with
// or without an offset, but not that p[i].m and (*p).m do.
func (st *symTable) localObject(n *Node, whole bool) NodeKind {
	switch n.Kind {
	case KindVar:
		if e := st.locals[n.Name]; e != nil && !e.isGlobal && !st.outerName(n.Name) {
			return KindVar
		}
	case KindFieldAccess:
		base := n.Children[0]
		if n.Op != "->" {
			return st.localObject(base, false)
		}
		if base.Kind == KindAddrOf {
			return st.localObject(base.Children[0], false) // (&v)->a is v.a
		}
	case KindIndexExpr:
		if base := n.Children[0]; base.Type == TypeIntArray {
			return st.localObject(base, false)
		} else if whole {
			return st.localAddress(base)
		}
	case KindDeref:
		if p := n.Children[0]; whole || p.Kind == KindAddrOf {
			return st.localAddress(p)
		}
	}
	return 0
}
