// arm64debug.go — what the code generator notes of each function for a debugger
// and an unwinder while it makes the code: the lines, the places of the
// variables and the steps of the frame (debugline.go, debugtypes.go,
// funcframe.go).
package main

import "strings"

// The registers that hold the frame, as DWARF numbers them.
const unwindRegX16, unwindRegX29, unwindRegX30, unwindRegSP = 16, 29, 30, 31

// here is the place of the next instruction in the code of the section, in bytes.
func (g *elfGen) here() int { return len(g.cb.instrs) * 4 }

// startLines begins the lines of fn, whose prologue has just been generated.
func (g *elfGen) startLines(fn *IRFunc) {
	g.nextLine = 0
	if fn.Debug == nil {
		return
	}
	g.made.lines = append(g.made.lines, codeLine{at: g.made.start, linePos: fn.Debug.decl})
	if fn.Debug.entry == 0 {
		g.startBody()
	}
}

// startBody notes that a debugger stops here for the function.
func (g *elfGen) startBody() {
	g.made.lines = append(g.made.lines, codeLine{at: g.here(), linePos: g.fn.Debug.decl, body: true})
}

// lineBefore notes the source line of the quad i, whose code comes next. Of
// two lines at one place the second stands: no code is of the first.
func (g *elfGen) lineBefore(i int) {
	if i > 0 && i == g.fn.Debug.entry {
		g.startBody()
	}
	lines := g.fn.Debug.lines
	for ; g.nextLine < len(lines) && lines[g.nextLine].quad <= i; g.nextLine++ {
		at, pos := g.here(), lines[g.nextLine].linePos
		if last := &g.made.lines[len(g.made.lines)-1]; last.at == at {
			last.linePos = pos
		} else {
			g.made.lines = append(g.made.lines, codeLine{at: at, linePos: pos})
		}
	}
}

// lineOfEnd puts the epilogue that comes next on the line of the closing brace,
// as gcc does: a debugger that stops there shows the variables at the end of
// the function. What the line of a return has no code for keeps its place.
func (g *elfGen) lineOfEnd() {
	d := g.fn.Debug
	if d == nil || d.end.line == 0 {
		return
	}
	if at, last := g.here(), g.made.lines[len(g.made.lines)-1]; last.at != at && last.linePos != d.end {
		g.made.lines = append(g.made.lines, codeLine{at: at, linePos: d.end})
	}
}

// placeVars says where the variables of the function are whose code has just
// been generated.
func (g *elfGen) placeVars() {
	d := g.fn.Debug
	if d == nil {
		return
	}
	at := func(quad int) int {
		if quad < len(g.quadAt) {
			return g.quadAt[quad]
		}
		return g.here()
	}
	place := func(v *debugVar) { v.off, v.placed = g.fr.offsets[v.made] }
	for _, p := range d.params {
		place(p)
	}
	d.body.each(func(b *debugBlock) {
		b.start, b.end = at(b.from), at(b.to)
		for _, v := range b.vars {
			place(v) // one with static storage has no place here
		}
	})
	d.sizes = map[string]int{}
	for i := range g.fn.Locals {
		if name := g.fn.Locals[i].Name; strings.HasPrefix(name, sizeVarPrefix) {
			d.sizes[name] = g.fr.offsets[name]
		}
	}
	d.chain, d.chained = g.fr.offsets[nestChain]
}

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
