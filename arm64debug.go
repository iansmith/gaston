// arm64debug.go — what the ARM64 code generator notes of each function for an
// unwinder while it makes the code (funcframe.go).
package main

import "slices"

// The registers that hold the frame, as DWARF numbers them.
const unwindRegX16, unwindRegX29, unwindRegX30, unwindRegSP = 16, 29, 30, 31

// here is the place of the next instruction in the code of the section, in bytes.
func (g *elfGen) here() int { return len(g.cb.instrs) * 4 }

// savedReg is a register that an asm statement saved, and the slot it is in.
// reg is gaston's number: 0–30 for X, vectorBase+n for Dn.
type savedReg struct {
	reg, off int
}

// dwarfReg is the DWARF number of a register of gaston's: SIMD&FP registers
// are 64 and up.
func dwarfReg(reg int) int {
	if reg >= vectorBase {
		return 64 + reg - vectorBase
	}
	return reg
}

// unwindOp notes what holds after the instruction that was just made.
func (g *elfGen) unwindOp(code []byte) {
	if g.record {
		at := uint64(g.here() - g.made.start)
		g.made.steps = append(g.made.steps, frameStep{at: at, code: code})
	}
}

// cfaInSlot reports whether the caller's stack pointer is kept in the frame.
func (g *elfGen) cfaInSlot() bool { return g.fr.align > 16 }

// moveSP adds imm to SP, and calls step after each instruction that moves it,
// with what is still to be added. Two instructions are those of addImm.
func (g *elfGen) moveSP(imm int, step func(rest int)) {
	if low := imm % (1 << 12); low != 0 && low != imm && max(imm, -imm) < 1<<24 {
		g.addImm(regSP, regSP, imm-low)
		step(low)
		imm = low
	}
	g.addImm(regSP, regSP, imm)
	step(0)
}

// unwindSubSP takes the frame from SP.
func (g *elfGen) unwindSubSP(size int) {
	g.moveSP(-size, func(rest int) {
		if !g.cfaInSlot() {
			g.unwindOp(cfiDefCFA(unwindRegSP, size+rest))
		}
	})
}

// unwindAddSP gives the frame back.
func (g *elfGen) unwindAddSP(size int) {
	g.moveSP(size, func(rest int) { g.unwindOp(cfiDefCFA(unwindRegSP, rest)) })
}

func (g *elfGen) unwindAfterSTP() {
	if g.cfaInSlot() {
		g.unwindOp(append(cfiExpr(unwindRegX29, dwBreg(unwindRegSP, 0)), cfiExpr(unwindRegX30, dwBreg(unwindRegSP, 8))...))
		return
	}
	n := g.fr.frameSize
	g.unwindOp(append(cfiOffset(unwindRegX29, int64(-n)), cfiOffset(unwindRegX30, int64(8-n))...))
}

func (g *elfGen) unwindAfterFP() {
	if g.cfaInSlot() {
		g.unwindOp(append(cfiExpr(unwindRegX29, dwBreg(unwindRegX29, 0)), cfiExpr(unwindRegX30, dwBreg(unwindRegX29, 8))...))
		return
	}
	g.unwindOp(cfiDefCFA(unwindRegX29, g.fr.frameSize))
}

func (g *elfGen) unwindEpilogueStart() {
	g.unwindOp([]byte{cfaRemember})
}

func (g *elfGen) unwindAfterLDP() {
	code := append(cfiRestore(unwindRegX29), cfiRestore(unwindRegX30)...)
	if g.cfaInSlot() {
		g.unwindOp(append(code, cfiDefCFAExpr(append(dwBreg(unwindRegSP, g.fr.entrySP), dwOpDeref))...))
		return
	}
	g.unwindOp(append(code, cfiDefCFA(unwindRegSP, g.fr.frameSize)...))
}

func (g *elfGen) unwindAfterSPRestored() {
	g.unwindOp(cfiDefCFA(unwindRegSP, 0))
}

func (g *elfGen) unwindEpilogueEnd() {
	g.unwindOp([]byte{cfaRestoreState})
}

func (g *elfGen) unwindBefore(q Quad) {
	if !g.record {
		return
	}
	switch g.asmPhase {
	case 1:
		if !g.asmSavesReg(q) {
			g.unwindAsmSaved()
			g.asmPhase = 2
		}
	case 4:
		// The statement is over: every restore sequence has run, and
		// the registers are in the entry as restored. A save of the
		// next statement starts a new description.
		if q.Op != IRLabel && q.Op != IRJump {
			g.asmSaves, g.asmPhase, g.asmRestored, g.asmRestoreNeed = nil, 0, 0, 0
		}
	}
}

// unwindAfter is called after the code of q, the quad with the number i.
func (g *elfGen) unwindAfter(i int, q Quad) {
	if !g.record {
		return
	}
	if g.asmSavesReg(q) && (g.asmPhase == 0 || g.asmPhase == 1) {
		g.asmSaves = append(g.asmSaves, savedReg{g.asmSaveReg(q), g.asmSaveOff(i, q)})
		g.asmPhase = 1
		return
	}
	if q.Op == IRAsm && g.asmPhase == 2 {
		// An asm goto restores on the fall-through and again on each
		// stub. The entry keeps saying the registers are saved until
		// the last of those sequences: DWARF cannot split the paths.
		g.asmPhase = 3
		g.asmRestoreNeed = 1 + len(q.asmStubs())
		return
	}
	if g.asmPhase == 3 && g.asmRestores(q) {
		g.asmRestored++
		if g.asmRestored >= len(g.asmSaves) {
			g.asmRestoreNeed--
			g.asmRestored = 0
			if g.asmRestoreNeed <= 0 {
				g.unwindOp([]byte{cfaRestoreState})
				g.asmPhase, g.asmRestoreNeed = 4, 0
			}
		}
	}
}

func (g *elfGen) unwindAsmSaved() {
	code := []byte{cfaRemember}
	for _, s := range g.asmSaves {
		if g.cfaInSlot() {
			code = append(code, cfiExpr(dwarfReg(s.reg), dwBreg(unwindRegX29, s.off))...)
			continue
		}
		code = append(code, cfiOffset(int64(dwarfReg(s.reg)), int64(s.off-g.fr.frameSize))...)
	}
	g.unwindOp(code)
}

func (g *elfGen) asmSaveReg(q Quad) int {
	if q.Op == IRVecStore {
		return vectorBase + q.Src2.IVal
	}
	return q.Src2.IVal
}

func (g *elfGen) asmSavesReg(q Quad) bool {
	return (q.Op == IRRegStore || q.Op == IRVecStore) && calleeSaved(g.asmSaveReg(q))
}

func (g *elfGen) asmRestores(q Quad) bool {
	if q.Op != IRRegLoad && q.Op != IRVecLoad {
		return false
	}
	reg := q.Src2.IVal
	if q.Op == IRVecLoad {
		reg += vectorBase
	}
	return slices.ContainsFunc(g.asmSaves, func(s savedReg) bool { return s.reg == reg })
}

func (g *elfGen) asmSaveOff(i int, q Quad) int {
	if q.Op == IRRegStore {
		return g.fr.offsets[q.Dst.Name]
	}
	// The address of the slot was taken shortly before.
	name := q.Src1.Name
	for i--; i >= 0; i-- {
		if p := g.fn.Quads[i]; p.Op == IRGetAddr && p.Dst.Name == name {
			return g.fr.offsets[p.Src1.Name]
		}
	}
	return g.fr.offsets[name]
}
