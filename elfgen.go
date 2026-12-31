// elfgen.go — ARM64 machine code for gaston: the code generator that
// objgen.go wraps in a relocatable object, and the routines that the linker
// supplies itself.
//
// Nothing in the code depends on its own size or on that of the program. The
// address of a variable, string literal or function is computed with ADRP and
// ADD, which reach 4 GiB (emitAddr); a floating-point constant is built in a
// register (emitFPconst); a frame offset of any size is added in a scratch
// register (mem, addImm); and a function whose conditional branches would not
// reach is generated again with branches that do (genFunc). What still has a
// limit, a call or jump of more than 128 MiB, is an error, as is every operand
// that an instruction cannot encode (arm64enc.go).
package main

import (
	"encoding/binary"
	"fmt"
)

// ── ELF code generator ────────────────────────────────────────────────────────

// elfGen translates one IRProgram to binary ARM64 code.
type elfGen struct {
	cb            *codeBuilder
	pendingParams []paramArg         // params accumulate before each IRCall
	cmpN          int                // counter for synthetic comparison labels
	fn            *IRFunc
	fr            *frame
	isGlobalPtr   map[string]bool    // no longer read (globalKind has the type)
	globalKind    map[string]TypeKind // declared kind of each global scalar; aggregates and 128-bit scalars are absent
	funcRetType   map[string]TypeKind // function name → return type; no longer read (IRCall carries the type)
	structDefs    map[string]*StructDef // struct type definitions
	// ET_REL object-file mode:
	isObjMode  bool
	localFuncs map[string]bool // functions defined in this compilation unit
	unit       *asmUnit        // the assembler of the text in the file, nil if there is none
	asms       []*asmText      // of the statements that go to it
	outerFrames map[*IRFunc]*frame // of functions around nested ones (nestedgen.go)
	asmLoad    bool            // loading the operands of an asm: X14 and X15 may hold some
	// What an unwinder needs of each function, by its label (machounwind.go);
	// framed is the frame of the one being made, which emitPrologue says.
	frames map[string]machoFrame
	framed machoFrame
}

// globalKinds returns the declared kind of each global that is a scalar held in
// a register. Aggregates and 16-byte scalars but the default long double are left out.
func globalKinds(irp *IRProgram) map[string]TypeKind {
	kinds := make(map[string]TypeKind)
	for _, gbl := range irp.Globals {
		if _, scalar := scalarSize(gbl.Type); scalar && !isWide(gbl.Type) {
			kinds[gbl.Name] = gbl.Type
		}
	}
	return kinds
}

// newLabel returns a unique internal label for comparison temporaries.
func (g *elfGen) newLabel() string {
	l := fmt.Sprintf("gaston_%s_cmp%d", g.fn.Name, g.cmpN)
	g.cmpN++
	return l
}

// irLabel returns the label for an IR-level named label within a function.
func (g *elfGen) irLabel(extra string) string {
	return codeLabel(g.fn.Name, extra)
}

// ── load / store helpers ──────────────────────────────────────────────────────

// frameBase returns the frame-base register: regFP when the function has VLAs
// (SP may move), regSP otherwise.
func (g *elfGen) frameBase() int {
	if g.fr.hasVLA {
		return regFP
	}
	return regSP
}

// Every data access goes through the four *Mem functions below, which access
// exactly as many bytes as an object of the given kind has.

// mem emits the load or store enc, given in its scaled unsigned-offset form,
// for an operand of size bytes at [base + off]. off may be any value.
func (g *elfGen) mem(enc func(rt, rn, byteOff int) uint32, size, rt, base, off int) {
	switch {
	case off >= 0 && off%size == 0 && off/size < 4096:
		g.cb.emit(enc(rt, base, off))
	case off >= -256 && off < 256:
		g.cb.emit(enc(rt, base, 0)&^(1<<24) | uint32(off&0x1FF)<<12) // unscaled form
	default:
		g.addImm(regX17, base, off)
		g.cb.emit(enc(rt, regX17, 0))
	}
}

// addImm emits rd = rn + imm for any imm; rd and rn may be SP. For an imm of
// more than 24 bits it uses X17, which rn must then not be.
func (g *elfGen) addImm(rd, rn, imm int) {
	low, high := encADDimm, encADDimmLSL12
	abs := imm
	if imm < 0 {
		low, high, abs = encSUBimm, encSUBimmLSL12, -imm
	}
	switch {
	case abs >= 0 && abs < 1<<12:
		g.cb.emit(low(rd, rn, abs))
	case abs >= 0 && abs < 1<<24:
		g.cb.emit(high(rd, rn, abs>>12))
		if abs&0xFFF != 0 {
			g.cb.emit(low(rd, rd, abs&0xFFF))
		}
	default:
		if rn == regX17 {
			encFail("offset %d from X17, the scratch register for offsets", imm)
		}
		g.cb.emitMOVimm(regX17, int64(imm))
		g.cb.emit(encADDext(rd, rn, regX17))
	}
}

func memSize(kind TypeKind) int {
	size, ok := scalarSize(kind)
	if !ok {
		panic(fmt.Sprintf("elfgen: memory access of non-scalar kind %v", kind))
	}
	return size
}

// loadMem loads an integer of the given kind, extended to 64 bits.
func (g *elfGen) loadMem(kind TypeKind, rd, base, off int) {
	signed := isSignedMem(kind)
	size := memSize(kind)
	enc := encLDRuoff
	switch size {
	case 1:
		enc = encLDRBuoff
		if signed {
			enc = encLDRSBuoff
		}
	case 2:
		enc = encLDRH
		if signed {
			enc = encLDRSH
		}
	case 4:
		enc = encLDRWuoff
		if signed {
			enc = encLDRSWuoff
		}
	case 16:
		panic("elfgen: 128-bit integer loaded into one register")
	}
	g.mem(enc, size, rd, base, off)
}

// storeMem stores the low bytes of rt as an integer of the given kind.
func (g *elfGen) storeMem(kind TypeKind, rt, base, off int) {
	size := memSize(kind)
	enc := encSTRuoff
	switch size {
	case 1:
		enc = encSTRBuoff
	case 2:
		enc = encSTRH
	case 4:
		enc = encSTRWuoff
	case 16:
		panic("elfgen: 128-bit integer stored from one register")
	}
	g.mem(enc, size, rt, base, off)
}

// fpLoadMem loads a floating-point object as a double. A long double holds a
// double in its low 8 bytes and zero in the rest.
func (g *elfGen) fpLoadMem(kind TypeKind, fd, base, off int) {
	if kind == TypeFloat {
		g.mem(encLDRSuoff, 4, fd, base, off)
		g.cb.emit(encFCVTSD(fd, fd))
		return
	}
	if isHalf(kind) {
		g.mem(encLDRHfp, 2, fd, base, off)
		g.halfToDouble(fd, kind)
		return
	}
	g.mem(encLDRDuoff, 8, fd, base, off)
}

// fpStoreMem stores the double in fd as a floating-point object. It destroys fd
// if kind is TypeFloat.
func (g *elfGen) fpStoreMem(kind TypeKind, fd, base, off int) {
	switch kind {
	case TypeFloat:
		g.cb.emit(encFCVTDS(fd, fd))
		g.mem(encSTRSuoff, 4, fd, base, off)
	case TypeFP16, TypeFloat16, TypeBF16:
		g.halfFromDouble(fd, kind)
		g.mem(encSTRHfp, 2, fd, base, off)
	case TypeLongDouble:
		// Writing Dn cleared the upper half of Qn.
		g.mem(encSTRQuoff, 16, fd, base, off)
	default:
		g.mem(encSTRDuoff, 8, fd, base, off)
	}
}

// operand returns the location of the storage of a temporary or named variable,
// and the kind that its accesses have: the declared type of a scalar variable, or
// def. It may use X9.
func (g *elfGen) operand(addr IRAddr, def TypeKind) (base, off int, kind TypeKind) {
	kind = def
	if addr.Kind == AddrGlobal {
		if k, ok := g.globalKind[addr.Name]; ok {
			kind = k
		}
		g.cb.emitGlobalAddr(addr.Name) // X9 = &global
		return regX9, 0, kind
	}
	off, ok := g.fr.offsets[addr.Name]
	if !ok {
		if in, f := g.outerFrame(addr.Name); f != nil {
			if k, ok := f.kind[addr.Name]; ok {
				kind = k
			}
			g.frameOfNest(in, regX9)
			return regX9, f.offsets[addr.Name], kind
		}
		panic(fmt.Sprintf("elfgen: no frame slot for %q in %s", addr.Name, g.fn.Name))
	}
	if k, ok := g.fr.kind[addr.Name]; ok {
		kind = k
	}
	return g.frameBase(), off, kind
}

// load emits instructions to load the value of addr into register rd (0..7).
func (g *elfGen) load(addr IRAddr, rd int) {
	switch addr.Kind {
	case AddrConst:
		g.cb.emitMOVimm(rd, int64(addr.IVal))
	case AddrTemp, AddrLocal, AddrGlobal:
		base, off, kind := g.operand(addr, TypeLong)
		if isFPType(kind) {
			// The bits of an FP variable wanted in a general register.
			panic(fmt.Sprintf("elfgen: integer load of floating-point variable %q in %s", addr.Name, g.fn.Name))
		}
		if base == regSP && memSize(kind) == 8 && off%8 == 0 && off/8 < 4096 {
			g.cb.emitLDRsp(rd, off)
		} else {
			g.loadMem(kind, rd, base, off)
		}
		g.checkShadow(addr, rd, false)
	}
}

// store emits instructions to store register rd into dst.
func (g *elfGen) store(rd int, dst IRAddr) {
	switch dst.Kind {
	case AddrTemp, AddrLocal, AddrGlobal:
		base, off, kind := g.operand(dst, TypeLong)
		if isFPType(kind) {
			panic(fmt.Sprintf("elfgen: integer store to floating-point variable %q in %s", dst.Name, g.fn.Name))
		}
		g.storeMem(kind, rd, base, off)
		if off, ok := g.shadowOf(dst); ok {
			g.storeMem(kind, rd, base, off)
		}
	}
}

// fpLoad emits instructions to load an FP value into D register fd (0..7).
func (g *elfGen) fpLoad(addr IRAddr, fd int) {
	switch addr.Kind {
	case AddrFConst:
		g.cb.emitFPconst(fd, addr.FVal.float64())
	case AddrTemp, AddrLocal, AddrGlobal:
		base, off, kind := g.operand(addr, TypeDouble)
		if !isFPType(kind) {
			panic(fmt.Sprintf("elfgen: floating-point load of integer variable %q in %s", addr.Name, g.fn.Name))
		}
		g.fpLoadMem(kind, fd, base, off)
		g.checkShadow(addr, fd, true)
	}
}

// fpStore emits instructions to store the double in fd into dst. It destroys fd
// if dst is a float variable.
func (g *elfGen) fpStore(fd int, dst IRAddr) {
	switch dst.Kind {
	case AddrTemp, AddrLocal, AddrGlobal:
		base, off, kind := g.operand(dst, TypeDouble)
		if !isFPType(kind) {
			panic(fmt.Sprintf("elfgen: floating-point store to integer variable %q in %s", dst.Name, g.fn.Name))
		}
		if off, ok := g.shadowOf(dst); ok {
			g.fpStoreMem(kind, fd, base, off)
		}
		g.fpStoreMem(kind, fd, base, off)
	}
}

// load128 loads a 128-bit value from the 16-byte object addr into (rdLo, rdHi),
// or the bits of a binary128 constant.
func (g *elfGen) load128(addr IRAddr, rdLo, rdHi int) {
	switch addr.Kind {
	case AddrFConst:
		g.cb.emitMOVimm(rdLo, int64(addr.FVal.lo))
		g.cb.emitMOVimm(rdHi, int64(addr.FVal.hi))
	case AddrTemp, AddrLocal, AddrGlobal:
		base, off, _ := g.operand(addr, TypeInt128)
		g.loadMem(TypeLong, rdLo, base, off)
		g.loadMem(TypeLong, rdHi, base, off+8)
	}
}

// store128 stores (rdLo, rdHi) into the 16-byte object dst.
func (g *elfGen) store128(rdLo, rdHi int, dst IRAddr) {
	switch dst.Kind {
	case AddrTemp, AddrLocal, AddrGlobal:
		base, off, _ := g.operand(dst, TypeInt128)
		g.storeMem(TypeLong, rdLo, base, off)
		g.storeMem(TypeLong, rdHi, base, off+8)
	}
}

// loadQuad loads a binary128 value into Q register v, and storeQuad stores one.
// A constant uses X9.
func (g *elfGen) loadQuad(addr IRAddr, v int) {
	if addr.Kind == AddrFConst {
		g.cb.emitFPbits(v, addr.FVal.lo) // clears the upper half
		if addr.FVal.hi != 0 {
			g.cb.emitMOVimm(regX9, int64(addr.FVal.hi))
			g.cb.emit(encFMOVtoTop(v, regX9))
		}
		return
	}
	base, off, _ := g.operand(addr, TypeQuad)
	g.fpMove(true, 16, v, base, off)
}

func (g *elfGen) storeQuad(v int, dst IRAddr) {
	base, off, _ := g.operand(dst, TypeQuad)
	g.fpMove(false, 16, v, base, off)
}

// emitFPCmpBool emits: Dst = (Src1 cond Src2) as integer 0 or 1.
// FCMP(E) D0, D1 computes D0 − D1 and sets NZCV flags. The ordering comparisons
// use FCMPE, which raises the invalid exception for a quiet NaN.
func (g *elfGen) emitFPCmpBool(q Quad, cond int) {
	g.fpLoad(q.Src1, 0)
	g.fpLoad(q.Src2, 1)
	if q.signalsNaN() {
		g.cb.emit(encFCMPED(0, 1))
	} else {
		g.cb.emit(encFCMPD(0, 1))
	}
	g.cb.emit(encCSET(regX0, cond))
	g.store(regX0, q.Dst)
}

// storageAddr loads the address of the storage of addr into rd.
func (g *elfGen) storageAddr(addr IRAddr, rd int) {
	base, off, _ := g.operand(addr, TypeLong)
	g.addImm(rd, base, off)
}

// aggregateBase loads the address of an aggregate into rd. An operand naming an
// aggregate or 128-bit variable stands for that variable's address; any other
// operand is a value holding the address. It uses X9.
func (g *elfGen) aggregateBase(addr IRAddr, rd int) {
	inline := false
	switch addr.Kind {
	case AddrGlobal:
		_, scalar := g.globalKind[addr.Name]
		inline = !scalar
	case AddrLocal, AddrTemp:
		inline = g.fr.isArrBase[addr.Name]
		if _, f := g.outerFrame(addr.Name); f != nil && !g.fr.has(addr.Name) {
			inline = f.isArrBase[addr.Name]
		}
	}
	if inline {
		g.storageAddr(addr, rd)
	} else {
		g.load(addr, rd)
	}
}

// loadBytes loads the bytes at [base + off], at most 8 and n of them, into rd
// without reading beyond them. It uses X17.
func (g *elfGen) loadBytes(rd, base, off, n int) {
	if n > 8 {
		n = 8
	}
	done := 0
	for _, kind := range []TypeKind{TypeLong, TypeUnsignedInt, TypeUnsignedShort, TypeUnsignedChar} {
		unit := memSize(kind)
		if n-done < unit {
			continue
		}
		if done == 0 {
			g.loadMem(kind, rd, base, off)
		} else {
			g.loadMem(kind, regX17, base, off+done)
			g.cb.emit(encLSLimm(regX17, regX17, 8*done))
			g.cb.emit(encORR(rd, rd, regX17))
		}
		done += unit
	}
}

// ── prologue / epilogue ───────────────────────────────────────────────────────

// emitSubSP subtracts imm, a multiple of 16, from SP; emitAddSP adds it. SP
// stays a multiple of 16 in between. They use X17 for more than 16 MiB.
func (g *elfGen) emitSubSP(imm int) {
	if imm != 0 {
		g.addImm(regSP, regSP, -imm)
	}
}

func (g *elfGen) emitAddSP(imm int) {
	if imm != 0 {
		g.addImm(regSP, regSP, imm)
	}
}

func (g *elfGen) emitEpilogue() {
	if g.fr.hasVLA {
		// SP may have moved below FP due to VLA allocation.
		// Restore SP = FP so the saved FP/LR are at [SP, #0].
		g.cb.emit(encADDimm(regSP, regFP, 0))
	}
	g.cb.emit(encLDP(regFP, regLR, regSP, 0))
	if g.fr.align > 16 {
		g.loadMem(TypeLong, regX16, regSP, g.fr.entrySP)
		g.cb.emit(encADDimm(regSP, regX16, 0))
	} else {
		g.emitAddSP(g.fr.frameSize)
	}
	g.cb.emit(encRET())
}

// ── IR quad emission ──────────────────────────────────────────────────────────

// genFunc emits the code of fn. A conditional branch or ADR reaches 1 MiB,
// which is enough for nearly every function, so the code is first generated
// with them. If one then does not reach its label, the function is generated
// again with the far forms.
//
// An operand that an instruction cannot encode is an error that names fn.
func (g *elfGen) genFunc(fn *IRFunc) (err error) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(encError)
			if !ok {
				panic(r)
			}
			err = fmt.Errorf("function '%s': cannot encode an instruction: %s", fn.Name, e)
		}
	}()
	g.cb.alignCode(max(fn.Align, leastAlign()))
	m := g.cb.mark()
	g.cb.far = false
	g.genFuncBody(fn)
	if g.cb.needsFar(m) {
		g.cb.rollback(m)
		g.cb.far = true
		g.genFuncBody(fn)
		g.cb.far = false
	}
	label := funcLabel(fn.Name)
	if g.cb.funcEnds != nil {
		g.cb.funcEnds[label] = len(g.cb.instrs)
	}
	if g.frames != nil {
		g.frames[label] = g.framed
	}
	return nil
}

func (g *elfGen) genFuncBody(fn *IRFunc) {
	g.fn = fn
	g.fr = buildFrame(fn)
	g.cmpN = 0
	g.pendingParams = g.pendingParams[:0]

	g.cb.defineLabel(funcLabel(fn.Name))
	g.emitPrologue(fn)

	for i, q := range fn.Quads {
		switch q.Op {
		case IREnter:
			// prologue already emitted

		case IRLabel:
			g.cb.defineLabel(g.irLabel(q.Extra))

		case IRJump:
			g.cb.emitB(g.irLabel(q.Extra))

		case IRJumpT:
			g.load(q.Src1, regX0)
			g.cb.emit(encCMPimm0(regX0))
			g.cb.emitBcond(condNE, g.irLabel(q.Extra))

		case IRJumpF:
			g.load(q.Src1, regX0)
			g.cb.emit(encCMPimm0(regX0))
			g.cb.emitBcond(condEQ, g.irLabel(q.Extra))

		case IRCopy:
			g.load(q.Src1, regX0)
			g.store(regX0, q.Dst)

		case IRAdd:
			g.emitArith(q, encADDreg)
		case IRSub:
			g.emitArith(q, encSUBreg)
		case IRMul:
			g.emitArith(q, encMUL)
		case IRDiv:
			g.emitArith(q, encSDIV)
		case IRMod:
			g.emitMod(q)
		case IRUDiv:
			g.emitArith(q, encUDIV)
		case IRUMod:
			g.emitUMod(q)
		case IRBitAnd:
			g.emitArith(q, encAND)
		case IRBitOr:
			g.emitArith(q, encORR)
		case IRBitXor:
			g.emitArith(q, encEOR)
		case IRShl:
			g.emitArith(q, encLSLV)
		case IRShr:
			g.emitArith(q, encASRV)
		case IRUShr:
			g.emitArith(q, encLSRV)
		case IRBitNot:
			g.load(q.Src1, regX0)
			g.cb.emit(encMVN(regX0, regX0))
			g.extend(regX0, q.TypeHint)
			g.store(regX0, q.Dst)

		case IRLt:
			g.emitCmpBool(q, condLT)
		case IRLe:
			g.emitCmpBool(q, condLE)
		case IRGt:
			g.emitCmpBool(q, condGT)
		case IRGe:
			g.emitCmpBool(q, condGE)
		case IREq:
			g.emitCmpBool(q, condEQ)
		case IRNe:
			g.emitCmpBool(q, condNE)
		case IRULt:
			g.emitCmpBool(q, condLO)
		case IRULe:
			g.emitCmpBool(q, condLS)
		case IRUGt:
			g.emitCmpBool(q, condHI)
		case IRUGe:
			g.emitCmpBool(q, condHS)

		case IRGetAddr:
			g.aggregateBase(q.Src1, regX0)
			g.store(regX0, q.Dst)

		case IRAddrOf:
			g.storageAddr(q.Src1, regX0)
			g.store(regX0, q.Dst)

		case IRSignExtend, IRZeroExtend:
			g.load(q.Src1, regX0)
			top := q.Src2.IVal - 1
			if q.Op == IRSignExtend {
				g.cb.emit(encSBFM(regX0, regX0, 0, top))
			} else {
				g.cb.emit(encUBFM(regX0, regX0, 0, top))
			}
			g.store(regX0, q.Dst)

		case IRCLZ:
			g.load(q.Src1, regX0)
			if q.TypeHint == TypeUnsignedInt {
				// 32-bit __builtin_clz: use 32-bit CLZ (counts from bit 31)
				g.cb.emit(encCLZ32(regX0, regX0))
			} else {
				g.cb.emit(encCLZ(regX0, regX0))
			}
			g.store(regX0, q.Dst)

		case IRCTZ:
			g.load(q.Src1, regX0)
			if q.TypeHint == TypeUnsignedInt {
				g.cb.emit(encRBIT32(regX0, regX0))
				g.cb.emit(encCLZ32(regX0, regX0))
			} else {
				g.cb.emit(encRBIT(regX0, regX0))
				g.cb.emit(encCLZ(regX0, regX0))
			}
			g.store(regX0, q.Dst)

		case IRPopcount:
			// FMOV D0, X0; CNT V0.8B, V0.8B; ADDV B0, V0.8B; UMOV W0, V0.B[0]
			g.load(q.Src1, regX0)
			g.cb.emit(encFMOVfromGP(0, regX0)) // FMOV D0, X0
			g.cb.emit(encCNT8B(0, 0))           // CNT  V0.8B, V0.8B
			g.cb.emit(encADDVb(0, 0))           // ADDV B0, V0.8B
			g.cb.emit(encUMOVb0(regX0, 0))      // UMOV W0, V0.B[0]
			g.store(regX0, q.Dst)

		case IRFfs:
			// ffs(x) = 0 if x==0, else ctz(x)+1.
			// ARM64: CMP X0,#0; RBIT X1,X0; CLZ X1,X1; ADD X1,X1,#1; CSEL X0,XZR,X1,EQ
			g.load(q.Src1, regX0)
			g.cb.emit(encCMPimm0(regX0))                      // CMP X0, #0  (Z=1 if x==0)
			g.cb.emit(encRBIT(regX1, regX0))                  // RBIT X1, X0
			g.cb.emit(encCLZ(regX1, regX1))                   // CLZ  X1, X1  (= ctz(x))
			g.cb.emit(encADDimm(regX1, regX1, 1))             // ADD  X1, X1, #1
			g.cb.emit(encCSEL(regX0, regXZR, regX1, condEQ)) // CSEL X0, XZR, X1, EQ
			g.store(regX0, q.Dst)

		case IR128Copy:
			g.load128(q.Src1, regX0, regX1)
			g.store128(regX0, regX1, q.Dst)

		case IR128Add:
			g.load128(q.Src1, regX0, regX1) // X0=lo1, X1=hi1
			g.load128(q.Src2, regX2, regX3) // X2=lo2, X3=hi2
			g.cb.emit(encADDS(regX0, regX0, regX2)) // X0 = lo1+lo2, flags
			g.cb.emit(encADC(regX1, regX1, regX3))  // X1 = hi1+hi2+carry
			g.store128(regX0, regX1, q.Dst)

		case IR128Sub:
			g.load128(q.Src1, regX0, regX1)
			g.load128(q.Src2, regX2, regX3)
			g.cb.emit(encSUBS(regX0, regX0, regX2)) // X0 = lo1-lo2, flags
			g.cb.emit(encSBC(regX1, regX1, regX3))  // X1 = hi1-hi2-borrow
			g.store128(regX0, regX1, q.Dst)

		case IR128Mul:
			// Modulo 2^128, the high word is hi(a_lo*b_lo) + a_lo*b_hi + a_hi*b_lo
			// for signed and unsigned operands alike.
			g.load128(q.Src1, regX0, regX1)
			g.load128(q.Src2, regX2, regX3)
			g.cb.emit(encMUL(regX4, regX0, regX2))
			g.cb.emit(encUMULH(regX5, regX0, regX2))
			g.cb.emit(encMUL(regX3, regX0, regX3))
			g.cb.emit(encMUL(regX1, regX1, regX2))
			g.cb.emit(encADDreg(regX5, regX5, regX3))
			g.cb.emit(encADDreg(regX5, regX5, regX1))
			g.store128(regX4, regX5, q.Dst)

		case IR128And:
			g.load128(q.Src1, regX0, regX1)
			g.load128(q.Src2, regX2, regX3)
			g.cb.emit(encAND(regX0, regX0, regX2))
			g.cb.emit(encAND(regX1, regX1, regX3))
			g.store128(regX0, regX1, q.Dst)

		case IR128Or:
			g.load128(q.Src1, regX0, regX1)
			g.load128(q.Src2, regX2, regX3)
			g.cb.emit(encORR(regX0, regX0, regX2))
			g.cb.emit(encORR(regX1, regX1, regX3))
			g.store128(regX0, regX1, q.Dst)

		case IR128Xor:
			g.load128(q.Src1, regX0, regX1)
			g.load128(q.Src2, regX2, regX3)
			g.cb.emit(encEOR(regX0, regX0, regX2))
			g.cb.emit(encEOR(regX1, regX1, regX3))
			g.store128(regX0, regX1, q.Dst)

		case IR128Neg:
			g.load128(q.Src1, regX0, regX1)
			g.cb.emit(encNEGS(regX0, regX0)) // X0 = -lo, flags
			g.cb.emit(encNGC(regX1, regX1))  // X1 = ~hi + carry
			g.store128(regX0, regX1, q.Dst)

		case IR128Shl, IR128LShr, IR128AShr:
			g.emit128Shift(q)

		case IRI128ToFP, IRU128ToFP:
			g.emit128ToFP(q)
		case IRFPTo128:
			g.emitFPTo128(q)

		case IR128FromU64:
			// 128-bit zero-extension of a 64-bit value.
			g.load(q.Src1, regX0)
			g.cb.emit(encMOVZ(regX1, 0, 0)) // hi = 0
			g.store128(regX0, regX1, q.Dst)

		case IR128FromI64:
			// 128-bit sign-extension of a 64-bit signed value.
			g.load(q.Src1, regX0)
			g.cb.emit(encASR(regX1, regX0, 63)) // hi = sign bit replicated
			g.store128(regX0, regX1, q.Dst)

		case IR64From128:
			// Narrow 128→64: take the lo half.
			g.load128(q.Src1, regX0, regX1)
			g.store(regX0, q.Dst)

		case IR128Eq:
			// (a_lo^b_lo)|(a_hi^b_hi) == 0
			g.load128(q.Src1, regX0, regX1)
			g.load128(q.Src2, regX2, regX3)
			g.cb.emit(encEOR(regX0, regX0, regX2))
			g.cb.emit(encEOR(regX1, regX1, regX3))
			g.cb.emit(encORR(regX0, regX0, regX1))
			g.cb.emit(encCMPimm0(regX0))
			g.cb.emit(encCSET(regX0, condEQ))
			g.store(regX0, q.Dst)

		case IR128Ne:
			// (a_lo^b_lo)|(a_hi^b_hi) != 0
			g.load128(q.Src1, regX0, regX1)
			g.load128(q.Src2, regX2, regX3)
			g.cb.emit(encEOR(regX0, regX0, regX2))
			g.cb.emit(encEOR(regX1, regX1, regX3))
			g.cb.emit(encORR(regX0, regX0, regX1))
			g.cb.emit(encCMPimm0(regX0))
			g.cb.emit(encCSET(regX0, condNE))
			g.store(regX0, q.Dst)

		// 128-bit unsigned comparisons.
		// Pattern: SUBS lo; SBCS hi; CSET cond.
		// For < and >= : no operand swap (a - b), CSET LO/HS.
		// For > and <= : swap operands (b - a), CSET LO/HS.
		case IR128ULt:
			g.emit128Cmp(q, false, condLO) // a < b: a-b, LO (C=0)
		case IR128ULe:
			g.emit128Cmp(q, true, condHS)  // a <= b: b-a, HS (C=1 = b>=a)
		case IR128UGt:
			g.emit128Cmp(q, true, condLO)  // a > b: b-a, LO (C=0 = b<a)
		case IR128UGe:
			g.emit128Cmp(q, false, condHS) // a >= b: a-b, HS (C=1)

		// 128-bit signed comparisons. Same swap pattern but with signed conditions.
		case IR128SLt:
			g.emit128Cmp(q, false, condLT) // a < b: a-b, LT (N≠V)
		case IR128SLe:
			g.emit128Cmp(q, true, condGE)  // a <= b: b-a, GE (N=V = b>=a)
		case IR128SGt:
			g.emit128Cmp(q, true, condLT)  // a > b: b-a, LT (N≠V = b<a)
		case IR128SGe:
			g.emit128Cmp(q, false, condGE) // a >= b: a-b, GE (N=V)

		case IRRegLoad:
			g.asmLoad = true
			g.load(q.Src1, q.Src2.IVal)
			g.asmLoad = false
		case IRAsm:
			if n := q.Src2.IVal; n > 0 {
				g.asmText(&fn.Quads[i], g.asms[n-1])
				continue
			}
			for i := 0; i < len(q.Extra); i += 4 {
				g.cb.emit(binary.LittleEndian.Uint32([]byte(q.Extra[i : i+4])))
			}
		case IRRegStore:
			g.store(q.Src2.IVal, q.Dst)
		case IRVecLoad, IRVecStore:
			g.asmVec(q)

		case IRTrap:
			g.cb.emit(0xD4207D00) // BRK #1000, as gcc: the process gets SIGTRAP

		case IRFrameAddr:
			// __builtin_frame_address(0) — return current frame pointer (X29/FP).
			g.cb.emit(encMOVreg(regX0, 29)) // MOV X0, X29 (FP register)
			g.store(regX0, q.Dst)

		case IRLabelAddr:
			// &&label — load PC-relative address of a user label.
			// Emits: ADR X0, gaston_fn_user_labelname
			g.cb.emitADR(regX0, g.labelOf(q.Extra))
			g.store(regX0, q.Dst)

		case IRIndirectJump:
			// goto *expr — load pointer from Src1 and branch to it.
			g.load(q.Src1, regX16) // X16 = IP0, intra-procedure scratch
			g.cb.emit(encBR(regX16))

		case IRStrAddr:
			g.cb.emitAddr(regX0, addrOfString, q.Extra)
			g.store(regX0, q.Dst)

		case IRFieldLoad:
			g.load(q.Src1, regX0)
			g.loadMem(q.TypeHint, regX0, regX0, q.Src2.IVal)
			g.store(regX0, q.Dst)

		case IRFieldStore:
			g.load(q.Dst, regX0)
			g.load(q.Src1, regX1)
			g.storeMem(q.TypeHint, regX1, regX0, q.Src2.IVal)

		case IRFFieldLoad:
			g.load(q.Src1, regX0)
			g.fpLoadMem(q.TypeHint, 0, regX0, q.Src2.IVal)
			g.fpStore(0, q.Dst)

		case IRFFieldStore:
			g.load(q.Dst, regX0)
			g.fpLoad(q.Src1, 0)
			g.fpStoreMem(q.TypeHint, 0, regX0, q.Src2.IVal)

		// ── floating-point operations ────────────────────────────────────
		case IRFAdd:
			g.fpLoad(q.Src1, 0)
			g.fpLoad(q.Src2, 1)
			g.cb.emit(encFADDD(0, 0, 1))
			g.fpRound(0, q.TypeHint)
			g.fpStore(0, q.Dst)
		case IRFSub:
			g.fpLoad(q.Src1, 0)
			g.fpLoad(q.Src2, 1)
			g.cb.emit(encFSUBD(0, 0, 1))
			g.fpRound(0, q.TypeHint)
			g.fpStore(0, q.Dst)
		case IRFMul:
			g.fpLoad(q.Src1, 0)
			g.fpLoad(q.Src2, 1)
			g.cb.emit(encFMULD(0, 0, 1))
			g.fpRound(0, q.TypeHint)
			g.fpStore(0, q.Dst)
		case IRFDiv:
			g.fpLoad(q.Src1, 0)
			g.fpLoad(q.Src2, 1)
			g.cb.emit(encFDIVD(0, 0, 1))
			g.fpRound(0, q.TypeHint)
			g.fpStore(0, q.Dst)
		case IRFNeg:
			g.fpLoad(q.Src1, 0)
			g.cb.emit(encFNEGD(0, 0))
			g.fpStore(0, q.Dst)
		case IRFCopy:
			g.fpLoad(q.Src1, 0)
			g.fpStore(0, q.Dst)
		case IRFLt:
			g.emitFPCmpBool(q, condMI) // unlike LT, false when unordered
		case IRFLe:
			g.emitFPCmpBool(q, condLS) // unlike LE, false when unordered
		case IRFGt:
			g.emitFPCmpBool(q, condGT)
		case IRFGe:
			g.emitFPCmpBool(q, condGE)
		case IRFEq:
			g.emitFPCmpBool(q, condEQ)
		case IRFNe:
			g.emitFPCmpBool(q, condNE)
		case IRIntToDouble, IRUintToDouble:
			g.load(q.Src1, regX0)
			g.emitIntToFP(0, regX0, q.Op == IRUintToDouble, q.TypeHint)
			g.fpStore(0, q.Dst)
		case IRDoubleToInt:
			g.fpLoad(q.Src1, 0)
			g.emitFPToInt(regX0, 0, q.TypeHint)
			g.store(regX0, q.Dst)
		case IRFloorToInt, IRCeilToInt:
			g.fpLoad(q.Src1, 0)
			g.cb.emit(encFCVTtoward(regX0, 0, q.Op == IRCeilToInt, q.TypeHint != TypeInt))
			if q.TypeHint == TypeInt {
				g.cb.emit(encSXTW(regX0, regX0))
			}
			g.store(regX0, q.Dst)
		case IRFRound:
			g.fpLoad(q.Src1, 0)
			g.fpRound(0, q.TypeHint)
			g.fpStore(0, q.Dst)

		case IRStructCopy:
			if q.Src1.Kind == AddrFConst { // a binary128 constant
				g.aggregateBase(q.Dst, 10)
				g.load128(q.Src1, regX0, regX1)
				g.cb.emit(encSTP(regX0, regX1, 10, 0))
				continue
			}
			g.aggregateBase(q.Src1, 11)
			g.aggregateBase(q.Dst, 10)
			g.copyBlock(10, 11, q.copyCount())

		case IRParam, IRFParam:
			g.pendingParams = append(g.pendingParams, paramArg{
				addr: q.Src1, typ: q.TypeHint, structTag: q.StructTag, unnamed: q.Quiet,
			})

		case IRCall:
			g.emitCall(q)

		case IRFMA:
			g.emitFMA(q)

		case IRSimd:
			g.emitSimd(q)

		case IRAtomicLoad, IRAtomicStore, IRAtomicRMW, IRAtomicCAS, IRBarrier:
			g.emitAtomic(q)

		case IRVAStart:
			g.emitVAStart(q)

		case IRVAArg:
			g.emitVAArg(q)

		case IRAllocaAlloc:
			// alloca(size): allocate size bytes on the stack, 16-byte aligned.
			// Src1 = byte count, Src2 = alignment if more than 16. Dst = frame slot for base pointer.
			g.load(q.Src1, regX0)
			g.cb.emit(encADDimm(regX0, regX0, 15))         // X0 += 15 (round-up bias)
			g.cb.emitMOVimm(regX1, -16)                    // X1 = 0xFFFF…FFF0
			g.cb.emit(encAND(regX0, regX0, regX1))         // X0 &= ~15 (align to 16)
			g.cb.emit(encSUBext(regSP, regSP, regX0))      // SP -= aligned_size
			g.cb.emit(encADDimm(regX0, regSP, 0))          // X0 = SP (alloca base)
			if q.Src2.IVal > 16 {
				g.cb.emit(encANDimmAlign(regX0, regX0, q.Src2.IVal))
				g.cb.emit(encADDimm(regSP, regX0, 0))
			}
			g.store(regX0, q.Dst)                          // save base in FP-relative slot

		case IRStackSave:
			g.cb.emit(encADDimm(regX0, regSP, 0))
			g.store(regX0, q.Dst)

		case IRStackRestore:
			if q.Src1.Kind != AddrNone {
				g.load(q.Src1, regX0)
				g.cb.emit(encADDimm(regSP, regX0, 0))
			}

		case IRSaveRegs, IRRestoreRegs:
			g.emitSetjmpRegs(q)

		case IRNonlocalGoto:
			g.emitNonlocalGoto(q)

		case IRTrampoline:
			g.emitTrampoline(q)

		case IRLongjmp:
			g.emitLongjmp(q)

		case IRBswap:
			g.load(q.Src1, regX0)
			switch q.TypeHint {
			case TypeUnsignedShort: // bswap16: REV16 W0, W0; zero-extend to 16 bits
				g.cb.emit(encREV16(regX0, regX0))
				g.cb.emit(encUXTH(regX0, regX0))
			case TypeUnsignedInt: // bswap32: REV W0, W0 (32-bit REV, auto zero-extends)
				g.cb.emit(encREV32(regX0, regX0))
			default: // bswap64: REV X0, X0
				g.cb.emit(encREV64(regX0, regX0))
			}
			g.store(regX0, q.Dst)

		case IRFIsNaN:
			// __builtin_isnan(x): 1 if x is NaN, else 0.
			// FCMP Dn, Dn sets V=1 (unordered) when x is NaN.
			g.fpLoad(q.Src1, 0)                       // D0 = x
			g.cb.emit(encFCMPD(0, 0))                 // FCMP D0, D0
			g.cb.emit(encCSET(regX0, condVS))         // CSET X0, VS (1 if NaN)
			g.store(regX0, q.Dst)

		case IRFBits:
			g.fpLoad(q.Src1, 0)
			g.cb.emit(encFMOVtoGP(regX0, 0))
			g.store(regX0, q.Dst)

		case IRFAbs:
			g.fpLoad(q.Src1, 0)
			g.cb.emit(encFABSD(0, 0))
			g.fpStore(0, q.Dst)

		case IRFMaxNum:
			g.fpLoad(q.Src1, 0)
			g.fpLoad(q.Src2, 1)
			g.cb.emit(encFP2(fpFMAXNM, true, 0, 0, 1))
			g.fpStore(0, q.Dst)

		case IRFCopySign:
			// __builtin_copysign(mag, sgn): magnitude of Src1, sign of Src2.
			// Splice the sign bit of Src2 onto the magnitude of Src1 via integer ops.
			g.fpLoad(q.Src1, 0)                               // D0 = mag
			g.fpLoad(q.Src2, 1)                               // D1 = sgn
			g.cb.emit(encFMOVtoGP(regX0, 0))                 // X0 = bits(D0)
			g.cb.emit(encFMOVtoGP(regX1, 1))                 // X1 = bits(D1)
			g.cb.emit(encMOVZ(regX2, 0x8000, 48))            // X2 = sign bit mask (1<<63)
			g.cb.emit(encAND(regX1, regX1, regX2))           // X1 &= sign mask
			g.cb.emit(encMOVN(regX2, 0x8000, 48))            // X2 = ~(1<<63) = 0x7FFF...FFFF
			g.cb.emit(encAND(regX0, regX0, regX2))           // X0 &= ~sign (clear sign of mag)
			g.cb.emit(encORR(regX0, regX0, regX1))           // X0 = mag|sign
			g.cb.emit(encFMOVfromGP(0, regX0))               // FMOV D0, X0
			g.fpStore(0, q.Dst)

		case IRFuncAddr:
			if !q.Quiet && g.nestAddr(q.Extra, regX0) {
				g.store(regX0, q.Dst)
				continue
			}
			g.cb.emitAddr(regX0, addrOfFunc, funcLabel(q.Extra))
			g.store(regX0, q.Dst)

		case IRFuncPtrCall:
			g.emitCall(q)

		case IRReturn:
			g.emitReturn(q)
		}
	}
}

func (g *elfGen) emitArith(q Quad, enc func(rd, rn, rm int) uint32) {
	g.load(q.Src1, regX0)
	g.load(q.Src2, regX1)
	g.cb.emit(enc(regX0, regX0, regX1))
	g.extend(regX0, q.TypeHint)
	g.store(regX0, q.Dst)
}

// emitMod emits: Dst = Src1 % Src2 using SDIV + MSUB.
func (g *elfGen) emitMod(q Quad) {
	g.load(q.Src1, regX0)                                 // X0 = a
	g.load(q.Src2, regX1)                                 // X1 = b
	g.cb.emit(encSDIV(regX2, regX0, regX1))              // X2 = a / b (signed)
	g.cb.emit(encMSUB(regX0, regX2, regX1, regX0))       // X0 = a - X2*b
	g.store(regX0, q.Dst)
}

// emitUMod emits: Dst = Src1 % Src2 (unsigned) using UDIV + MSUB.
func (g *elfGen) emitUMod(q Quad) {
	g.load(q.Src1, regX0)
	g.load(q.Src2, regX1)
	g.cb.emit(encUDIV(regX2, regX0, regX1))             // X2 = a / b (unsigned)
	g.cb.emit(encMSUB(regX0, regX2, regX1, regX0))      // X0 = a - X2*b
	g.store(regX0, q.Dst)
}

func (g *elfGen) emitCmpBool(q Quad, cond int) {
	g.load(q.Src1, regX0)
	g.load(q.Src2, regX1)
	g.cb.emit(encCMPreg(regX0, regX1))
	g.cb.emit(encCSET(regX0, cond))
	g.store(regX0, q.Dst)
}

// emit128Cmp emits a branchless 128-bit comparison using SUBS + SBCS.
//
// For LT/LE (a < b, a <= b): compute a - b via SUBS a_lo, b_lo; SBCS a_hi, b_hi
//   Then CSET with LO/LS (unsigned) or LT/LE (signed).
//
// For GT/GE (a > b, a >= b): equivalent to b < a / b <= a, so swap operands:
//   SUBS b_lo, a_lo; SBCS b_hi, a_hi; CSET LO/LS (unsigned) or LT/LE (signed).
//
// swapOps: true for GT/GE (swap Src1 and Src2 before subtraction).
// finalCond: the ARM64 condition for the desired relation after the swap.
func (g *elfGen) emit128Cmp(q Quad, swapOps bool, finalCond int) {
	g.load128(q.Src1, regX0, regX1) // X0=a_lo, X1=a_hi
	g.load128(q.Src2, regX2, regX3) // X2=b_lo, X3=b_hi
	if swapOps {
		// Compute b - a: SUBS b_lo, a_lo; SBCS b_hi, a_hi
		g.cb.emit(encSUBS(regXZR, regX2, regX0))
		g.cb.emit(encSBCS(regXZR, regX3, regX1))
	} else {
		// Compute a - b: SUBS a_lo, b_lo; SBCS a_hi, b_hi
		g.cb.emit(encSUBS(regXZR, regX0, regX2))
		g.cb.emit(encSBCS(regXZR, regX1, regX3))
	}
	g.cb.emit(encCSET(regX0, finalCond))
	g.store(regX0, q.Dst)
}
