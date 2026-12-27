package main

import "fmt"

// vmir.go: code for the values of VM structures (vmlayout.go).
//
// Such a value is, as that of any structure, the address of an object that
// has it. A copy is a loop, since IRStructCopy copies a constant number of
// bytes. Passed to a function, a VM structure is always a pointer to a copy
// that the callee owns, whatever its size.

// isRunTimeStruct reports whether n is an expression whose value is a VM
// structure.
func isRunTimeStruct(n *Node, defs map[string]*StructDef) bool {
	if n.Type != TypeStruct {
		return false
	}
	sd := defs[n.StructTag]
	return sd != nil && sd.SizeVar != ""
}

// heldBy returns the statement expression or the call in n that has a VM structure as its
// value and whose object, or a part of it, n designates or has the address of:
// "({ struct S s; ...; s; }).a[1]". Its storage was allocated at run time and
// is there after the statement expression until its user releases it. The
// result is nil for any other expression.
func heldBy(n *Node, defs map[string]*StructDef) *Node {
	for {
		switch n.Kind {
		case KindStmtExpr, KindCall, KindFuncPtrCall, KindIndirectCall:
			if !isRunTimeStruct(n, defs) {
				return nil
			}
			return n
		case KindFieldAccess:
			n = n.Children[0]
			if n.Type != TypeStruct {
				return nil
			}
		case KindIndexExpr, KindDeref:
			n = n.Children[0]
			if n.Type != TypeIntArray {
				return nil
			}
		case KindCommaExpr:
			n = n.Children[1]
		case KindCast:
			if n.Type != TypeStruct {
				return nil
			}
			n = n.Children[0]
		default:
			return nil
		}
	}
}

// usesHeld reports whether n reads a part of such an object that is a value of
// its own, so that the object is no longer needed after n.
func (g *irGen) usesHeld(n *Node) bool {
	return n.Type != TypeIntArray && !isRunTimeStruct(n, g.prog.StructDefs) && heldBy(n, g.prog.StructDefs) != nil
}

// partOfHeld returns the value of n, for which usesHeld holds, and releases
// the object.
func (g *irGen) partOfHeld(n *Node) IRAddr {
	use := g.beginUse()
	v := g.holding(func() IRAddr { return g.loadLVal(g.genLVal(n)) })
	if n.Type == TypeStruct {
		slot := g.allocStructSlot(n.StructTag)
		g.emit(Quad{Op: IRStructCopy, Dst: slot, Src1: v, Src2: constAddr(g.sizeof(typeOf(n)))})
		v = slot
	}
	g.release(use)
	return v
}

// holding calls value for a use that releases what a statement expression
// leaves allocated.
func (g *irGen) holding(value func() IRAddr) IRAddr {
	outer := g.vmHold
	g.vmHold = true
	v := value()
	g.vmHold = outer
	return v
}

// heldUse is what is allocated where the use of a value begins.
type heldUse struct{ vlas, held int }

func (g *irGen) beginUse() heldUse { return heldUse{len(g.vlas), g.vmHeld} }

// release ends the use: what was allocated since it began, which is so on
// every way to this place, is released.
func (g *irGen) release(use heldUse) {
	g.releaseVLAs(use.vlas)
	g.vlas, g.vmHeld = g.vlas[:use.vlas], use.held
}

// runTimeStmtExpr is genStmtExpr for the statement expression n whose value is
// a VM structure. It leaves allocated what holds the value, for the user of
// it: at the end of the full expression it would be unknown whether n was
// evaluated at all, "c && ({ ... }).k".
func (g *irGen) runTimeStmtExpr(n *Node) IRAddr {
	if !g.vmHold {
		panic(layoutError{err: fmt.Errorf("the value of this statement expression is not used in a supported way")})
	}
	depth := g.scopeDepth()
	val := g.genStmtExprBody(n)
	if len(g.cleanup.live) > depth.cleanups {
		val = g.copyOfRunTime(val, typeOf(n)) // a cleanup may change the variable it is
	}
	g.runCleanups(depth.cleanups)
	g.cleanup.live = g.cleanup.live[:depth.cleanups]
	if len(g.vlas) > depth.vlas {
		g.vmHeld++
	}
	return val
}

// copyOfRunTime allocates a copy of the VM structure val.
func (g *irGen) copyOfRunTime(val IRAddr, ct *CType) IRAddr {
	size := g.addrOf(sizeVarOf(ct, g.prog.StructDefs))
	src := g.aggregatePtr(val)
	name := fmt.Sprintf("#vm%d", g.tempN)
	g.tempN++
	g.allocVLA(name, size, alignofCT(ct, g.prog.StructDefs))
	dst := g.aggregatePtr(IRAddr{Kind: AddrLocal, Name: name})
	g.copyRunTime(dst, src, size)
	return dst
}

// copyRunTimeArgs replaces the VM structures among the arguments of a call by
// copies that the callee may modify. All arguments have been evaluated: what
// alloca took in one stays. The result releases the copies after the call.
func (g *irGen) copyRunTimeArgs(slots []callArgSlot) (release func()) {
	release = func() {}
	for i := range slots {
		if s := &slots[i]; s.runTime != nil {
			s.addr = g.copyOfRunTime(s.addr, s.runTime)
			release = func() { g.release(s.use) }
		}
	}
	return release
}

// copyRunTime copies as many bytes as the variable bytes says, no more, from
// the address src to dst. They may be the same.
func (g *irGen) copyRunTime(dst, src, bytes IRAddr) {
	words := g.genArith("&", TypeUnsignedLong, bytes, constAddr(-8))
	from := g.newTemp()
	g.emit(Quad{Op: IRCopy, Dst: from, Src1: src})
	part := func(start, end IRAddr, size int, kind TypeKind) {
		g.eachObject(start, end, size, func(to IRAddr) {
			g.storeMem(to, 0, kind, g.loadMem(from, 0, kind))
			g.emit(Quad{Op: IRAdd, Dst: from, Src1: from, Src2: constAddr(size)})
		})
	}
	middle := g.binTemp(IRAdd, dst, words)
	part(dst, middle, 8, TypeLong)
	part(middle, g.binTemp(IRAdd, dst, bytes), 1, TypeUnsignedChar)
}
