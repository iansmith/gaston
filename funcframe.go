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

const (
	unwindRegX29, unwindRegX30, unwindRegSP = 29, 30, 31 // as DWARF numbers them

	// Of an expression of DWARF.
	dwOpDeref  = 0x06
	dwOpBreg0  = 0x70
	dwOpBreg29 = dwOpBreg0 + unwindRegX29
	dwOpBreg31 = dwOpBreg0 + unwindRegSP

	cfaDefCFAExpression = 0x0f
	cfaExpression       = 0x10
	cfaNop              = 0

	unwindRegX16 = 16
)

// funcFrame is the frame of a function of the C code as its prologue leaves
// it, in what an unwinder needs. emitPrologue says it, where the code is
// that makes it so; here it is only written down. ops are the call frame
// instructions at each place of the function, filled as the code is made.
type funcFrame struct {
	prologue uint64 // the bytes of code that set the frame up
	// X29 and X30 are saved one above the other, X29 first, record bytes
	// above where X29 points.
	record int
	// The caller's stack pointer is callerSP bytes above where X29 points.
	// Or, with inSlot, it is kept in the frame, slot bytes above there: a
	// frame that is aligned to more than 16 bytes does that.
	callerSP int
	slot     int
	inSlot   bool
	ops      []frameStep
}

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

// instructions are the call frame instructions of the function, from the
// places that the code generator recorded.
func (f funcFrame) instructions() []byte {
	var b []byte
	var pc uint64
	for _, op := range f.ops {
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

// recordsFrames reports whether the steps of the frames are asked for.
func (g *elfGen) recordsFrames() bool { return g.frames != nil || g.debug }

func (g *elfGen) unwindPC() uint64 {
	return uint64(len(g.cb.instrs)-g.cb.labels[funcLabel(g.fn.Name)]) * 4
}

func (g *elfGen) unwindOp(code []byte) {
	if !g.recordsFrames() || len(code) == 0 {
		return
	}
	g.framed.ops = append(g.framed.ops, frameStep{at: g.unwindPC(), code: code})
}

// unwindSubSP subtracts imm from SP and, for a frame whose CFA is then SP
// plus what was taken, says so after each instruction that moves SP.
func (g *elfGen) unwindSubSP(imm int) {
	if imm == 0 {
		return
	}
	taken := 0
	step := func() {
		if !g.framed.inSlot {
			g.unwindOp(cfiDefCFA(unwindRegSP, taken))
		}
	}
	abs := imm
	switch {
	case abs < 1<<12:
		g.cb.emit(encSUBimm(regSP, regSP, abs))
		taken = abs
		step()
	case abs < 1<<24:
		g.cb.emit(encSUBimmLSL12(regSP, regSP, abs>>12))
		taken = abs &^ 0xFFF
		step()
		if abs&0xFFF != 0 {
			g.cb.emit(encSUBimm(regSP, regSP, abs&0xFFF))
			taken = abs
			step()
		}
	default:
		g.cb.emitMOVimm(regX17, int64(-imm))
		g.cb.emit(encADDext(regSP, regSP, regX17))
		taken = abs
		step()
	}
}

func (g *elfGen) unwindAddSP(imm int) {
	if imm == 0 {
		g.unwindAfterSPRestored()
		return
	}
	left := imm
	abs := imm
	switch {
	case abs < 1<<12:
		g.cb.emit(encADDimm(regSP, regSP, abs))
		left = 0
	case abs < 1<<24:
		g.cb.emit(encADDimmLSL12(regSP, regSP, abs>>12))
		left = abs & 0xFFF
		if left != 0 {
			g.unwindOp(cfiDefCFA(unwindRegSP, left))
			g.cb.emit(encADDimm(regSP, regSP, left))
			left = 0
		}
	default:
		g.cb.emitMOVimm(regX17, int64(imm))
		g.cb.emit(encADDext(regSP, regSP, regX17))
		left = 0
	}
	if left == 0 {
		g.unwindAfterSPRestored()
	}
}

func (g *elfGen) unwindAfterSTP() {
	if g.framed.inSlot {
		g.unwindOp(append(cfiExpr(unwindRegX29, dwBreg(unwindRegSP, 0)), cfiExpr(unwindRegX30, dwBreg(unwindRegSP, 8))...))
		return
	}
	n := g.framed.callerSP
	g.unwindOp(append(cfiOffset(unwindRegX29, int64(-n)), cfiOffset(unwindRegX30, int64(8-n))...))
}

func (g *elfGen) unwindAfterFP() {
	if g.framed.inSlot {
		g.unwindOp(append(cfiExpr(unwindRegX29, dwBreg(unwindRegX29, 0)), cfiExpr(unwindRegX30, dwBreg(unwindRegX29, 8))...))
		return
	}
	g.unwindOp(cfiDefCFA(unwindRegX29, g.framed.callerSP))
}

func (g *elfGen) unwindEpilogueStart() {
	g.unwindOp([]byte{cfaRemember})
}

func (g *elfGen) unwindAfterLDP() {
	code := append(cfiRestore(unwindRegX29), cfiRestore(unwindRegX30)...)
	if g.framed.inSlot {
		g.unwindOp(append(code, cfiDefCFAExpr(append(dwBreg(unwindRegSP, g.framed.slot), dwOpDeref))...))
		return
	}
	g.unwindOp(append(code, cfiDefCFA(unwindRegSP, g.framed.callerSP)...))
}

func (g *elfGen) unwindAfterSPRestored() {
	g.unwindOp(cfiDefCFA(unwindRegSP, 0))
}

func (g *elfGen) unwindEpilogueEnd() {
	g.unwindOp([]byte{cfaRestoreState})
}

func (g *elfGen) unwindBefore(q Quad) {
	if !g.recordsFrames() {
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

func (g *elfGen) unwindAfter(q Quad) {
	if !g.recordsFrames() {
		return
	}
	if g.asmSavesReg(q) && (g.asmPhase == 0 || g.asmPhase == 1) {
		g.asmSaves = append(g.asmSaves, savedReg{g.asmSaveReg(q), g.asmSaveOff(q)})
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
		if g.framed.inSlot {
			code = append(code, cfiExpr(dwarfReg(s.reg), dwBreg(unwindRegX29, s.off))...)
			continue
		}
		code = append(code, cfiOffset(int64(dwarfReg(s.reg)), int64(s.off-g.framed.callerSP))...)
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

func (g *elfGen) asmSaveOff(q Quad) int {
	if q.Op == IRRegStore {
		return g.fr.offsets[q.Dst.Name]
	}
	name := q.Src1.Name
	for _, p := range g.fn.Quads {
		if p.Op == IRGetAddr && p.Dst.Name == name {
			return g.fr.offsets[p.Src1.Name]
		}
	}
	return g.fr.offsets[name]
}
