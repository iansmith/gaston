package main

// Struct-valued expressions. The IR has no struct values: genExpr represents
// one by its address, either a frame slot or global (AddrLocal, AddrGlobal) or
// a temp or pointer variable holding a pointer: see aggregatePtr.

// genStructArg evaluates a struct argument. The result is storage in the frame
// that a call may pass in registers or, when the convention passes a pointer
// to a copy, hand over to the callee, which may modify it.
func (g *irGen) genStructArg(arg *Node) IRAddr {
	src := g.genStructValue(arg)
	switch arg.Kind {
	case KindCall, KindFuncPtrCall, KindIndirectCall:
		return src // a slot of its own
	case KindVar:
		if src.Kind == AddrLocal && !abiTypeOf(TypeStruct, arg.StructTag, g.prog.StructDefs).byRef {
			return src
		}
	}
	slot := g.allocStructSlot(arg.StructTag)
	g.emit(Quad{Op: IRStructCopy, Dst: slot, Src1: src, Src2: constAddr(g.sizeof(typeOf(arg)))})
	return slot
}

// finishCall emits the parameters and the call q for call node n, and returns
// the storage of its result. A struct result always goes to a fresh slot: the
// destination of an assignment may be visible to the callee.
func (g *irGen) finishCall(q Quad, n *Node, slots []callArgSlot) IRAddr {
	defer g.copyRunTimeArgs(slots)()
	g.emitCallArgParams(slots)
	q.TypeHint = n.Type
	if n.Type == TypeStruct {
		q.StructTag = n.StructTag
		if q.Src2 = g.takeRunTimeResult(n); q.Src2.Kind == AddrNone {
			q.Src2 = g.allocStructSlot(n.StructTag)
		}
		g.emit(q)
		return q.Src2
	}
	q.Dst = g.callResult(n.Type)
	g.emit(q)
	return q.Dst
}
