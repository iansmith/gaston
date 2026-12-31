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

// setjmpRegs is the local that holds the registers, a word for each. In which
// order is the code generator's business (IRSaveRegs, IRRestoreRegs).
const setjmpRegs = "#setjmp_regs"

// preservedRegs is the number of registers that a function keeps for its caller.
func preservedRegs() int {
	n := 0
	for reg := range vectorBase + 32 {
		if tgt.asm.operands().preserved(reg) {
			n++
		}
	}
	return n
}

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
		g.addLocal(setjmpRegs, arrayCType(leafCType(TypeLong), preservedRegs()), 0)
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
