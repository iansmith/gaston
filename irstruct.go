package main

// Struct-valued expressions. The IR has no struct values: genExpr represents
// one by its address, either a frame slot or global (AddrLocal, AddrGlobal) or
// a temp or pointer variable holding a pointer.

// genStructExpr evaluates an expression of struct type. ok is false for the
// kinds whose ordinary code already yields an address.
func (g *irGen) genStructExpr(n *Node) (addr IRAddr, ok bool) {
	switch n.Kind {
	case KindDeref:
		return g.structPtr(g.genExpr(n.Children[0])), true
	case KindArrayVar, KindIndexExpr:
		return g.fieldBasePtr(&Node{Kind: KindFieldAccess, Op: ".", Children: []*Node{n}}), true
	case KindArray2D:
		return g.genExpr(&Node{Kind: KindAddrOf, Type: TypePtr, Pointee: structCType(n.StructTag),
			Children: []*Node{n}}), true
	case KindTernary:
		result := g.newTemp()
		elseLbl, endLbl := g.newLabel(), g.newLabel()
		g.emit(Quad{Op: IRJumpF, Src1: g.genExpr(n.Children[0]), Extra: elseLbl})
		g.emit(Quad{Op: IRCopy, Dst: result, Src1: g.structPtr(g.genExpr(n.Children[1]))})
		g.emitJump(endLbl)
		g.emitLabel(elseLbl)
		g.emit(Quad{Op: IRCopy, Dst: result, Src1: g.structPtr(g.genExpr(n.Children[2]))})
		g.emitLabel(endLbl)
		return result, true
	case KindAssign:
		src := g.genExpr(n.Children[1])
		dst := g.genExpr(n.Children[0])
		g.emit(Quad{Op: IRStructCopy, Dst: dst, Src1: src, StructTag: n.StructTag})
		return dst, true
	}
	return IRAddr{}, false
}

// structPtr returns a temp holding the address of the struct that addr, a
// result of genExpr, represents.
func (g *irGen) structPtr(addr IRAddr) IRAddr {
	if addr.Kind == AddrTemp {
		return addr
	}
	tmp := g.newTemp()
	if addr.Kind == AddrConst {
		g.emit(Quad{Op: IRCopy, Dst: tmp, Src1: addr})
	} else {
		g.emit(Quad{Op: IRGetAddr, Dst: tmp, Src1: addr})
	}
	return tmp
}

// genStructArg evaluates a struct argument. The result is storage in the frame
// that a call may pass in registers or, when the convention passes a pointer
// to a copy, hand over to the callee, which may modify it.
func (g *irGen) genStructArg(arg *Node) IRAddr {
	src := g.genExpr(arg)
	switch arg.Kind {
	case KindCall, KindFuncPtrCall, KindIndirectCall:
		return src // a slot of its own
	case KindVar:
		if src.Kind == AddrLocal && !abiTypeOf(TypeStruct, arg.StructTag, g.prog.StructDefs).byRef {
			return src
		}
	}
	slot := g.allocStructSlot(arg.StructTag)
	g.emit(Quad{Op: IRStructCopy, Dst: slot, Src1: src, StructTag: arg.StructTag})
	return slot
}

// finishCall emits the parameters and the call q for call node n, and returns
// the storage of its result. A struct result always goes to a fresh slot: the
// destination of an assignment may be visible to the callee.
func (g *irGen) finishCall(q Quad, n *Node, slots []callArgSlot) IRAddr {
	g.emitCallArgParams(slots)
	q.TypeHint = n.Type
	if n.Type == TypeStruct {
		q.StructTag = n.StructTag
		q.Src2 = g.allocStructSlot(n.StructTag)
		g.emit(q)
		return q.Src2
	}
	q.Dst = g.callResult(n.Type)
	g.emit(q)
	return q.Dst
}
