package main

import "slices"

// setjmpbuiltin.go — __builtin_setjmp and __builtin_longjmp.
//
// __builtin_setjmp(buf) stores in the words at buf what __builtin_longjmp(buf,
// 1) needs to come back: the frame pointer, the address of the code that
// follows and the stack pointer, in gcc's order, so that the two calls may
// come from different compilers. It gives 0, and 1 when control comes back.
//
// Nothing else of the processor's state is in the buffer. The code that gaston
// generates keeps no value in a register from one statement to the next, and
// it leaves alone the registers that a function must preserve. But the
// functions between the two calls may be another compiler's and have changed
// those, so the function that calls __builtin_setjmp keeps them in its frame
// and loads them again when control comes back. gcc saves them at the start
// of such a function and restores them at its end, to the same effect.

// setjmpRegs is the local that holds the registers: X19 to X28, then D8 to
// D15.
const (
	setjmpRegs     = "#setjmp_regs"
	setjmpRegCount = 18
)

// checkLongjmp requires of a call of __builtin_longjmp what gcc requires: the
// second argument, already checked, is the constant 1.
func (st *symTable) checkLongjmp(n *Node, errs *[]string) {
	v, ok := st.evalConst(n.Children[1])
	one := ok && !v.cplx && !v.isAddr() && (v.isFP && v.fval.trunc() == quadOf(1) || !v.isFP && v.ival == 1)
	if !one {
		*errs = append(*errs, "'__builtin_longjmp' second argument must be 1")
	}
}

// genBuiltinSetjmp generates __builtin_setjmp(buf).
func (g *irGen) genBuiltinSetjmp(n *Node) IRAddr {
	g.fn.ReturnsTwice = true // no storage is shared (frameshare.go)
	// One local for the function: the registers have the same values at
	// every call, those the function was entered with.
	regs := IRAddr{Kind: AddrLocal, Name: setjmpRegs}
	if !slices.ContainsFunc(g.fn.Locals, func(l IRLocal) bool { return l.Name == setjmpRegs }) {
		g.addLocal(setjmpRegs, arrayCType(leafCType(TypeLong), setjmpRegCount), 0)
	}
	buf := g.builtinArg(n, 0)
	back, done, result := g.newLabel(), g.newLabel(), g.newTemp()

	fp, pc, sp := g.newTemp(), g.newTemp(), g.newTemp()
	g.emit(Quad{Op: IRFrameAddr, Dst: fp})
	g.storeMem(buf, 0, TypeLong, fp)
	g.emit(Quad{Op: IRLabelAddr, Dst: pc, Extra: back})
	g.storeMem(buf, 8, TypeLong, pc)
	g.emit(Quad{Op: IRStackSave, Dst: sp})
	g.storeMem(buf, 16, TypeLong, sp)
	g.emit(Quad{Op: IRSaveRegs, Src1: regs})
	g.emit(Quad{Op: IRCopy, Dst: result, Src1: constAddr(0)})
	g.emitJump(done)

	g.emitLabel(back)
	g.emit(Quad{Op: IRRestoreRegs, Src1: regs})
	g.emit(Quad{Op: IRCopy, Dst: result, Src1: constAddr(1)})
	g.emitLabel(done)
	return result
}

// genBuiltinLongjmp generates __builtin_longjmp(buf, 1).
func (g *irGen) genBuiltinLongjmp(n *Node) {
	g.emit(Quad{Op: IRLongjmp, Src1: g.builtinArg(n, 0)})
}

// emitSetjmpRegs stores the registers that a function preserves in the local
// that q names, or loads them from it. It uses X9.
func (g *elfGen) emitSetjmpRegs(q Quad) {
	pair, fpPair := encSTP, encSTPD
	if q.Op == IRRestoreRegs {
		pair, fpPair = encLDP, encLDPD
	}
	g.aggregateBase(q.Src1, regX9)
	for i := 0; i < 5; i++ {
		g.cb.emit(pair(regX19+2*i, regX19+2*i+1, regX9, 16*i))
	}
	for i := 0; i < 4; i++ {
		g.cb.emit(fpPair(8+2*i, 8+2*i+1, regX9, 80+16*i))
	}
}

// emitLongjmp continues where the __builtin_setjmp that filled the buffer at
// q.Src1 was called. X0 is 1 there, the result: the code that gcc makes
// without optimization for a __builtin_setjmp in a function without calls
// takes it from the register.
func (g *elfGen) emitLongjmp(q Quad) {
	g.load(q.Src1, regX9)
	g.cb.emit(encLDRuoff(regX1, regX9, 8))
	g.cb.emit(encLDRuoff(regX2, regX9, 16))
	g.cb.emit(encLDRuoff(regFP, regX9, 0))
	g.cb.emit(encADDimm(regSP, regX2, 0))
	g.cb.emitMOVimm(regX0, 1)
	g.cb.emit(encBR(regX1))
}
