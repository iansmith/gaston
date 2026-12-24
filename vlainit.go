package main

// vlainit.go: "int v[n] = {};". C2X lets a variable length array have an empty
// initializer, and no other; GCC 13 takes it in every mode. All elements are
// zero.

// emptyInit reports whether the variable n has the initializer {}.
func emptyInit(n *Node) bool {
	return len(n.Children) == 1 && n.Children[0].Kind == KindInitList && len(n.Children[0].Children) == 0
}

// clearVLA clears the variable length array name of bytes bytes. Its storage
// is a multiple of 16 bytes (IRAllocaAlloc), so whole words may be stored.
func (g *irGen) clearVLA(name string, bytes IRAddr) {
	start := g.aggregatePtr(IRAddr{Kind: AddrLocal, Name: name})
	g.eachObject(start, g.binTemp(IRAdd, start, bytes), 8, func(p IRAddr) { g.storeMem(p, 0, TypeLong, constAddr(0)) })
}
