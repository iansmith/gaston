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

// release releases all arrays and VM structures but the oldest depth ones,
// which it knows to be allocated on every way to this place.
func (g *irGen) release(depth int) {
	g.releaseVLAs(depth)
	g.vlas = g.vlas[:min(depth, len(g.vlas))]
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
			release = func() { g.release(s.depth) }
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
