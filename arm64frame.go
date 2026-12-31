package main

// brkFrameCheck is the instruction that stops the program.
const brkFrameCheck = 0xD4200000 | 2001<<5

// checkShadow emits the comparison of register r, which was just loaded from
// the shared slot of addr, with the second slot. It uses X14 and X15, which
// hold nothing but the operands of asm statements in a function body; while
// those are being loaded it uses X17.
func (g *elfGen) checkShadow(addr IRAddr, r int, fp bool) {
	off, ok := g.shadowOf(addr)
	if !ok {
		return
	}
	x14, tmp := 14, 15
	if g.asmLoad {
		tmp = 17
	}
	g.loadMem(TypeLong, tmp, g.frameBase(), off)
	if fp {
		g.cb.emit(encFMOVtoGP(x14, r))
		r = x14
	}
	g.cb.emit(encEOR(tmp, tmp, r))
	g.cb.emit(0xB4000040 | uint32(tmp)) // CBZ, over the next instruction
	g.cb.emit(brkFrameCheck)
}
