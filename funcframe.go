package main

// funcframe.go: the frame of a function at each of its instructions, in the
// call frame instructions of DWARF.
//
// The code generator says each step where it makes the code for it: of the
// prologue, of each epilogue, and of an asm statement that saves registers.
// machounwind.go writes them in __eh_frame for macOS, where the system needs
// them, and dwarf5.go in .debug_frame for Linux, with -g only: no C program
// of Linux needs them to run, and a debugger finds the callers by them at any
// instruction.
//
// One thing is not said: __builtin_longjmp and a goto out of a nested function
// load the X29 of where they go a few instructions before they jump, and there
// the caller is wrong. To say it would change what an object for macOS has.

const (
	unwindRegX29, unwindRegX30, unwindRegSP = 29, 30, 31 // as DWARF numbers them

	// Of an expression of DWARF.
	dwOpDeref = 0x06
	dwOpBreg0 = 0x70

	cfaDefCFAExpression = 0x0f
	cfaExpression       = 0x10
	cfaNop              = 0

	unwindRegX16 = 16
)

// frameStep is a run of call frame instructions that take effect at a byte
// of the function: after the instruction before that byte has run.
type frameStep struct {
	at   uint64
	code []byte
}

func dwBreg(reg, off int) []byte {
	return append([]byte{dwOpBreg0 + byte(reg)}, asmLEB(int64(off), true, 0)...)
}

func cfiDefCFA(reg, off int) []byte { return uleb(cfaDefCFA, int64(reg), int64(off)) }

func cfiDefCFAExpr(expr []byte) []byte {
	return append([]byte{cfaDefCFAExpression, byte(len(expr))}, expr...)
}

func cfiExpr(reg int, expr []byte) []byte {
	b := uleb(cfaExpression, int64(reg))
	return append(append(b, byte(len(expr))), expr...)
}

func cfiRestore(reg int) []byte {
	if reg < 64 {
		return []byte{0xc0 | byte(reg)}
	}
	return uleb(cfaRestoreExt, int64(reg))
}

// frameSteps are the steps of a function in the order of its code. At its
// start the caller's stack pointer is the stack pointer. After the prologue it
// is as many bytes above X29 as the frame has, or, if the frame is aligned to
// more than 16 bytes, in the slot entrySP of the frame.
type frameSteps []frameStep

// instructions are the call frame instructions of the function.
func (steps frameSteps) instructions() []byte {
	var b []byte
	var pc uint64
	for _, op := range steps {
		if op.at < pc {
			continue
		}
		b = append(b, cfiAdvance(int64(op.at-pc))...)
		b = append(b, op.code...)
		pc = op.at
	}
	return b
}

// savedReg is a register that an asm statement saved, and the slot it is in.
// reg is gaston's number: 0–30 for X, asmVec0+n for Dn.
type savedReg struct {
	reg, off int
}

// dwarfReg is the DWARF number of a register of gaston's: SIMD&FP registers
// are 64 and up.
func dwarfReg(reg int) int {
	if reg >= asmVec0 {
		return 64 + reg - asmVec0
	}
	return reg
}

// unwindOp notes what holds after the instruction that was just made.
func (g *elfGen) unwindOp(code []byte) {
	if g.record {
		at := uint64(len(g.cb.instrs)-g.made.start) * 4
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
		return asmVec0 + q.Src2.IVal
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
		reg += asmVec0
	}
	for _, s := range g.asmSaves {
		if s.reg == reg {
			return true
		}
	}
	return false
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
