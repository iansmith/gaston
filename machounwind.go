package main

import "encoding/binary"

// machounwind.go: what an object file of macOS says for the unwinder
// (GAST-160).
//
// A program of C needs no unwinder to run. On macOS one walks its stack all
// the same: an exception of C++ or Objective-C that is thrown in what a C
// function called passes through that function's frame, and a debugger shows
// the callers. The unwinder of the system finds the caller of a function by
// a table, of which an object file has two parts.
//
//   - __LD,__compact_unwind has an entry of 32 bytes for each function: where
//     it begins, its length, a word that describes its frame (the encoding),
//     and for C++ the routine and the table that know its handlers. The
//     linker makes __TEXT,__unwind_info of them (macldunwind.go).
//   - __TEXT,__eh_frame has the description of each function of the C in the
//     call frame instructions of DWARF, as .eh_frame of ELF has. The compact
//     word then says only that it is there.
//
// The compact word can say one frame with a frame record: X29 and X30 at
// the top of it, so that the caller's stack pointer is X29 + 16. That is
// clang's frame. gaston's has the record at the bottom, where the stack
// pointer is after the prologue, with the variables above it
// (emitPrologue): the caller's stack pointer is X29 + the size of the
// frame. A frame that is aligned to more than 16 bytes keeps the caller's
// stack pointer in a slot. An array of variable length and alloca move the
// stack pointer and not X29, so they change nothing of the body.
//
// gaston's C uses none of the registers that a function keeps for its
// caller but X29 and X30, except around an asm statement that names one of
// them: that register is saved in the frame for the statement, and the
// entry says so while the statement runs.
//
// The compact word describes a function as a whole, after its prologue and
// before its epilogue, as clang's does. A debugger or a sampler that stops
// at any other instruction needs the steps, which only DWARF can say. Every
// function of the C therefore has an entry of __eh_frame, including one
// whose frame is the record alone.
//
// What assembly says with .cfi_ directives goes the same way, written by the
// assembler as LLVM's writes it (asmcfi.go).

// The encoding of a function's frame (<mach-o/compact_unwind_encoding.h>).
const (
	unwindModeMask      = 0x0F000000
	unwindModeFrameless = 0x02000000 // no frame record: the return address is in X30
	unwindModeDwarf     = 0x03000000 // see __eh_frame; a linker adds where
	unwindModeFrame     = 0x04000000 // a frame record at the top of the frame
	unwindHasLSDA       = 0x40000000
	unwindPersonality   = 0x30000000 // which routine, from 1, in a linked file
	unwindRoutineShift  = 28         // where that number begins
	unwindDwarfOffset   = 0x00FFFFFF // where in __eh_frame, in a linked file
	unwindStackShift    = 12         // of a frameless one: the size of the frame in units of 16 bytes
	unwindStackMax      = 0xFFF

	unwindEntryLen = 32 // of an entry of __LD,__compact_unwind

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

// The two sections, with the attributes that clang gives them, and the one
// that a linker makes of them.
var (
	machoCompactUnwind = machoSectionKind{seg: "__LD", name: "__compact_unwind", flags: machoSecAttrDebug}
	machoEHFrame       = machoSectionKind{seg: "__TEXT", name: "__eh_frame",
		flags: machoSecCoalesced | machoSecAttrNoTOC | machoSecAttrStrip | machoSecAttrLive}
	machoUnwindInfo = machoSectionKind{seg: "__TEXT", name: "__unwind_info"}
)

// machoFrame is the frame of a function of the C code as its prologue leaves
// it, in what an unwinder needs. emitPrologue says it, where the code is
// that makes it so; here it is only written down. ops are the call frame
// instructions at each place of the function, filled as the code is made.
type machoFrame struct {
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
	ops      []machoCFI
}

// machoCFI is a run of call frame instructions that take effect at a byte
// of the function: after the instruction before that byte has run.
type machoCFI struct {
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
func (f machoFrame) instructions() []byte {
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

// machoCIE is the entry of __eh_frame that the entries of the functions refer
// to, as clang writes it: the two pointers of an entry are distances of 8
// bytes from where they stand, a place in the code counts in bytes and one
// in the frame in units of 8, the return address is X30, and at the start of
// a function the caller's stack pointer is the stack pointer.
var machoCIE = []byte{16, 0, 0, 0, 0, 0, 0, 0, 1, 'z', 'R', 0, 1, 0x78, unwindRegX30, 1, 0x10, cfaDefCFA, unwindRegSP, 0}

// machoFramed is a function of the C code with the length of its code and its
// frame.
type machoFramed struct {
	sym    *machoSym
	length uint64
	machoFrame
}

// machoUnwind writes the entries of the functions fns, which are in the order
// of the code, at the end of the two sections. It returns the symbol that it
// puts at the start of what it adds to __eh_frame, for the relocations there
// to count from; nil if it adds nothing.
func machoUnwind(fns []machoFramed, compact, eh *machoSection) *machoSym {
	var start *machoSym
	for _, f := range fns {
		at := uint32(len(compact.data))
		compact.relocs = append(compact.relocs, machoReloc{addr: at, to: f.sym.sect, at: f.sym.value, length: 3, typ: machoRelUnsigned})
		encoding := uint32(unwindModeDwarf)
		compact.data = binary.LittleEndian.AppendUint64(compact.data, 0)
		compact.data = binary.LittleEndian.AppendUint32(compact.data, uint32(f.length))
		compact.data = binary.LittleEndian.AppendUint32(compact.data, encoding)
		compact.data = append(compact.data, make([]byte, 16)...) // no routine and no table of handlers
		if start == nil {
			eh.data = append(eh.data, make([]byte, alignUp(len(eh.data), 8)-len(eh.data))...)
			start = &machoSym{name: machoPrivatePrefix + ".eh_frame", typ: machoNSect, sect: eh, value: uint64(len(eh.data)), used: true}
			eh.data = append(eh.data, machoCIE...)
		}
		// The entry: its length, the distance back to the first one, where
		// the function begins as a distance from this word, its length,
		// and the instructions, to a multiple of 8 bytes.
		entry := len(eh.data)
		eh.data = binary.LittleEndian.AppendUint32(eh.data, 0)
		eh.data = binary.LittleEndian.AppendUint32(eh.data, uint32(entry+4)-uint32(start.value))
		begin := uint32(len(eh.data))
		eh.data = binary.LittleEndian.AppendUint64(eh.data, start.value-uint64(begin))
		eh.data = binary.LittleEndian.AppendUint64(eh.data, f.length)
		eh.data = append(append(eh.data, 0), f.instructions()...)
		for len(eh.data)%8 != 0 {
			eh.data = append(eh.data, cfaNop)
		}
		binary.LittleEndian.PutUint32(eh.data[entry:], uint32(len(eh.data)-entry-4))
		f.sym.used = true
		eh.relocs = append(eh.relocs,
			machoReloc{addr: begin, sym: start, length: 3, typ: machoRelSubtractor},
			machoReloc{addr: begin, sym: f.sym, length: 3, typ: machoRelUnsigned})
	}
	compact.size, eh.size = uint64(len(compact.data)), uint64(len(eh.data))
	return start
}

// machoSave is a register that an asm statement saved, and the slot it is in.
// reg is gaston's number: 0–30 for X, asmVec0+n for Dn.
type machoSave struct {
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

func (g *elfGen) unwindPC() uint64 {
	return uint64(len(g.cb.instrs)-g.cb.labels[funcLabel(g.fn.Name)]) * 4
}

func (g *elfGen) unwindOp(code []byte) {
	if g.frames == nil || len(code) == 0 {
		return
	}
	g.framed.ops = append(g.framed.ops, machoCFI{at: g.unwindPC(), code: code})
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
	if g.frames == nil {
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
	if g.frames == nil {
		return
	}
	if g.asmSavesReg(q) && (g.asmPhase == 0 || g.asmPhase == 1) {
		g.asmSaves = append(g.asmSaves, machoSave{g.asmSaveReg(q), g.asmSaveOff(q)})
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
