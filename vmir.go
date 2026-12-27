package main

// vmir.go: code for the values of VM structures (vmlayout.go).
//
// Such a value is, as that of any structure, the address of an object that
// has it. A copy is a loop, since IRStructCopy copies a constant number of
// bytes.

// isRunTimeStruct reports whether n is an expression whose value is a VM
// structure.
func isRunTimeStruct(n *Node, defs map[string]*StructDef) bool {
	if n.Type != TypeStruct {
		return false
	}
	sd := defs[n.StructTag]
	return sd != nil && sd.SizeVar != ""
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
