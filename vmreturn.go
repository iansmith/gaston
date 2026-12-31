package main

import "fmt"

// vmreturn.go: functions that return a VM structure (vmlayout.go): nested
// functions, whose type may name a type of the enclosing function, and calls
// through a pointer.
//
// As gcc has it, the result is always in memory, whatever its size turns out to
// be: the caller passes the address. It allocates it before it evaluates the
// arguments, and the user of the value releases it like that of a statement
// expression (heldBy).

// isRunTimeCall reports whether n is a call whose result is a VM structure.
func (g *irGen) isRunTimeCall(n *Node) bool {
	switch n.Kind {
	case KindCall, KindFuncPtrCall, KindIndirectCall:
		return isRunTimeStruct(n, g.prog.StructDefs)
	}
	return false
}

// runTimeResult allocates the result of the call n if that is a VM structure.
func (g *irGen) runTimeResult(n *Node) {
	if !g.isRunTimeCall(n) {
		return
	}
	if !g.vmHold {
		panic(layoutError{err: fmt.Errorf("the value of this call, whose size is known only at run time, is not used in a supported way")})
	}
	ct := typeOf(n)
	name := fmt.Sprintf("#vm%d", g.tempN)
	g.tempN++
	g.allocVLA(name, g.addrOf(sizeVarOf(ct, g.prog.StructDefs)), alignofCT(ct, g.prog.StructDefs))
	g.vmHeld++
	if g.vmResults == nil {
		g.vmResults = map[*Node]IRAddr{}
	}
	g.vmResults[n] = g.aggregatePtr(IRAddr{Kind: AddrLocal, Name: name})
}

// takeRunTimeResult returns what runTimeResult allocated for n, an AddrNone if
// nothing.
func (g *irGen) takeRunTimeResult(n *Node) IRAddr {
	at := g.vmResults[n]
	delete(g.vmResults, n)
	return at
}

// discardRunTimeCall generates n without its value if it is a call whose
// result is a VM structure.
func (g *irGen) discardRunTimeCall(n *Node) bool {
	if !g.isRunTimeCall(n) {
		return false
	}
	use := g.beginUse()
	g.holding(func() IRAddr { return g.genExpr(n) })
	g.release(use)
	return true
}

// returnRunTime generates the return of the value n if the function returns a
// VM structure.
func (g *irGen) returnRunTime(n *Node) bool {
	size := sizeVarOf(&CType{Kind: TypeStruct, Tag: g.fn.ReturnStructTag}, g.prog.StructDefs)
	if size == "" {
		return false
	}
	use := g.beginUse()
	val := g.holding(func() IRAddr { return g.aggregatePtr(g.genStructValue(n)) })
	dst := g.newTemp()
	g.emit(Quad{Op: IRCopy, Dst: dst, Src1: IRAddr{Kind: AddrLocal, Name: resultSlot}})
	g.copyRunTime(dst, val, g.addrOf(size))
	g.release(use)
	g.emitReturn(Quad{Op: IRReturn})
	return true
}
