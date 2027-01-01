package main

// AAPCS64 calls, prologues and returns for the ELF backend, and those of
// macOS, whose differences are in where an argument goes (abi.go).
//
// Values in the frame are kept in gaston's internal form: integers narrower
// than 64 bits extended according to their type, float as a double, long
// double as a double in the low half of 16 bytes, or with -musl as binary128.
// The ABI form of the first two differs, so every value is converted on its way
// in and out of argument and result registers.

// extend makes the low bits of rd a canonical value of integer type t: after
// an operation whose result may leave the range of t, and when a value arrives
// from code that, per the ABI, may leave the high bits of the register
// undefined. It emits nothing for 64-bit types and for TypeVoid (no hint).
func (g *elfGen) extend(rd int, t TypeKind) {
	size, ok := scalarSize(t)
	if !ok || size >= 8 {
		return
	}
	if isSignedMem(t) {
		g.cb.emit(encSBFM(rd, rd, 0, 8*size-1))
	} else {
		g.cb.emit(encUBFM(rd, rd, 0, 8*size-1))
	}
}

// fpToABI and fpFromABI convert register v between gaston's internal double
// and the register form of the FP type t. A D-register write clears the upper
// half of V, so long double needs no code.
func (g *elfGen) fpToABI(v int, t TypeKind) {
	if t == TypeFloat {
		g.cb.emit(encFCVTDS(v, v))
	}
	if isHalf(t) {
		g.halfFromDouble(v, t)
	}
}

func (g *elfGen) fpFromABI(v int, t TypeKind) {
	if t == TypeFloat {
		g.cb.emit(encFCVTSD(v, v))
	}
	if isHalf(t) {
		g.halfToDouble(v, t)
	}
}

// loadFPArg sets register v to the ABI form of the value addr of the FP type t,
// and storeFPArg stores such a register to dst.
func (g *elfGen) loadFPArg(addr IRAddr, v int, t TypeKind) {
	if t == TypeQuad {
		g.loadQuad(addr, v)
		return
	}
	g.fpLoad(addr, v)
	g.fpToABI(v, t)
}

func (g *elfGen) storeFPArg(v int, dst IRAddr, t TypeKind) {
	if t == TypeQuad {
		g.storeQuad(v, dst)
		return
	}
	g.fpFromABI(v, t)
	g.fpStore(v, dst)
}

// fpMove emits a load or store of the low elem bytes of register v.
func (g *elfGen) fpMove(load bool, elem, v, base, off int) {
	enc := map[int][2]func(rt, rn, off int) uint32{
		2:  {encSTRHfp, encLDRHfp},
		4:  {encSTRSuoff, encLDRSuoff},
		8:  {encSTRDuoff, encLDRDuoff},
		16: {encSTRQuoff, encLDRQuoff},
	}[elem]
	if load {
		g.mem(enc[1], elem, v, base, off)
	} else {
		g.mem(enc[0], elem, v, base, off)
	}
}

// copyBlock copies exactly size bytes from [src] to [dst]. It clobbers both
// registers and X12, X13.
func (g *elfGen) copyBlock(dst, src, size int) {
	const data, count = regX12, regX13
	off := 0
	if words := size / 8; words > 16 {
		g.cb.emitMOVimm(count, int64(words))
		g.cb.emit(encLDRpost(data, src, 8))
		g.cb.emit(encSTRpost(data, dst, 8))
		g.cb.emit(encSUBimm(count, count, 1))
		g.cb.emit(encCBNZ(count, -3))
		size -= words * 8
	}
	for ; size-off >= 8; off += 8 {
		g.cb.emit(encLDRuoff(data, src, off))
		g.cb.emit(encSTRuoff(data, dst, off))
	}
	if size-off >= 4 {
		g.cb.emit(encLDRWuoff(data, src, off))
		g.cb.emit(encSTRWuoff(data, dst, off))
		off += 4
	}
	if size-off >= 2 {
		g.cb.emit(encLDRH(data, src, off))
		g.cb.emit(encSTRH(data, dst, off))
		off += 2
	}
	if size-off >= 1 {
		g.cb.emit(encLDRBuoff(data, src, off))
		g.cb.emit(encSTRBuoff(data, dst, off))
	}
}

// structRegs loads or stores the registers from first that carry a struct
// whose storage starts at [base]. Stores go to a frame, where every object
// occupies whole 8-byte words; loads read only the struct's own bytes.
func (g *elfGen) structRegs(load bool, t abiType, first, base int) {
	for i := 0; i < t.n; i++ {
		switch {
		case t.fp:
			g.fpMove(load, t.elem, first+i, base, i*t.elem)
		case load:
			g.loadBytes(first+i, base, 8*i, t.size-8*i)
		default:
			g.cb.emit(encSTRuoff(first+i, base, 8*i))
		}
	}
}

// ── caller side ───────────────────────────────────────────────────────────────

// Scratch registers for arguments that travel in memory. They are neither
// argument registers nor callee-saved.
const (
	argScratchX = regX10 // and regX11
	argScratchV = 16
)

// emitArgs moves the pending parameters to their AAPCS64 locations and returns
// the bytes of stack it allocated; endCall releases them. In between SP has
// moved, so the frame is addressed through FP, as in functions with VLAs.
func (g *elfGen) emitArgs() (stackBytes int, spFrame bool) {
	params := g.pendingParams
	g.pendingParams = g.pendingParams[:0]
	var alloc argAllocator
	locs := make([]argLoc, len(params))
	for i, p := range params {
		if t := abiArgType(p.typ, p.structTag, g.structDefs); p.unnamed {
			locs[i] = alloc.unnamed(t)
		} else {
			locs[i] = alloc.next(t)
		}
	}
	stackBytes = (alloc.nsaa + 15) &^ 15
	if stackBytes > 0 {
		spFrame = !g.fr.hasVLA
		g.fr.hasVLA = true
		g.emitSubSP(stackBytes)
		for i, loc := range locs {
			if loc.onStack {
				g.emitArg(params[i], loc)
			}
		}
	}
	for i, loc := range locs {
		if !loc.onStack && loc.n > 0 {
			g.emitArg(params[i], loc)
		}
	}
	return stackBytes, spFrame
}

func (g *elfGen) endCall(stackBytes int, spFrame bool) {
	if stackBytes > 0 {
		g.emitAddSP(stackBytes)
	}
	if spFrame {
		g.fr.hasVLA = false
	}
}

// emitArg moves one argument into its registers or stack slot.
func (g *elfGen) emitArg(p paramArg, loc argLoc) {
	x, v := loc.reg, loc.reg
	if loc.onStack {
		x, v = argScratchX, argScratchV
	}
	switch {
	case p.typ == TypeStruct:
		if loc.byRef {
			g.aggregateBase(p.addr, x)
			break
		}
		first := x
		if loc.fp {
			first = v
		}
		g.aggregateBase(p.addr, regX9)
		g.structRegs(true, loc.abiType, first, regX9)
	case loc.fp:
		g.loadFPArg(p.addr, v, p.typ)
	case loc.n == 2:
		g.load128(p.addr, x, x+1)
	default:
		g.load(p.addr, x)
	}
	if !loc.onStack {
		return
	}
	for i := 0; i < loc.n; i++ {
		switch {
		case loc.fp:
			g.fpMove(false, loc.elem, v+i, regSP, loc.off+i*loc.elem)
		case loc.packed > 0:
			g.storeMem(p.typ, x, regSP, loc.off) // its own bytes and no more: the next argument is beside it
		default:
			g.mem(encSTRuoff, 8, x+i, regSP, loc.off+8*i)
		}
	}
}

// emitCall emits IRCall (callee named by Extra) and IRFuncPtrCall (callee
// address in Src1). TypeHint is the return type, TypeVoid when it is void or
// not known; for a struct, Src2 is the frame slot that receives it.
func (g *elfGen) emitCall(q Quad) {
	stackBytes, spFrame := g.emitArgs()
	if q.TypeHint == TypeStruct && q.StructTag != "" && abiTypeOf(q.TypeHint, q.StructTag, g.structDefs).byRef {
		g.aggregateBase(q.Src2, regX8) // the callee stores the result through X8
	}

	if q.Op == IRFuncPtrCall {
		g.load(q.Src1, regX16)
		g.cb.emit(encBLR(regX16))
	} else {
		label := funcLabel(q.Extra)
		g.emitChain(q.Extra)
		if g.isObjMode && !g.localFuncs[q.Extra] {
			if !g.cb.emitCallNoPLT(label) {
				g.cb.emitBLextern(label)
			}
		} else {
			g.cb.emitBL(label)
		}
	}
	g.endCall(stackBytes, spFrame)
	g.takeResult(q)
}

// takeResult stores the result of the call q from the registers that it is in.
func (g *elfGen) takeResult(q Quad) {
	ret := abiTypeOf(q.TypeHint, q.StructTag, g.structDefs)
	switch {
	case q.TypeHint == TypeStruct && q.StructTag != "":
		if !ret.byRef {
			g.aggregateBase(q.Src2, regX9)
			g.structRegs(false, ret, 0, regX9)
		}
	case q.Dst.Kind == AddrNone:
	case ret.fp:
		g.storeFPArg(0, q.Dst, q.TypeHint)
	case ret.n == 2:
		g.store128(regX0, regX1, q.Dst)
	default:
		g.extend(regX0, q.TypeHint) // the ABI leaves the upper bits undefined
		g.store(regX0, q.Dst)
	}
}

// emitFMA emits IRFMA.
func (g *elfGen) emitFMA(q Quad) {
	for i, p := range g.pendingParams {
		g.fpLoad(p.addr, i)
		g.fpToABI(i, p.typ)
	}
	g.pendingParams = g.pendingParams[:0]
	if q.TypeHint == TypeFloat {
		g.cb.emit(encFMADDS(0, 0, 1, 2))
	} else {
		g.cb.emit(encFMADDD(0, 0, 1, 2))
	}
	g.fpFromABI(0, q.TypeHint)
	g.fpStore(0, q.Dst)
}

// ── callee side ───────────────────────────────────────────────────────────────

// incoming returns the base and immediate that address byte off of the
// stack-argument area, which starts where SP was on entry.
func (g *elfGen) incoming(off int) (base, imm int) {
	if g.fr.align > 16 {
		g.incomingAddr(regX16, off)
		return regX16, 0
	}
	off += g.fr.frameSize
	if off <= 4095*4 { // reachable with every access size used here
		return regSP, off
	}
	g.cb.emitMOVimm(regX17, int64(off))
	g.cb.emit(encADDext(regX17, regSP, regX17))
	return regX17, 0
}

// incomingAddr sets rd to the address of byte off of the stack-argument area.
func (g *elfGen) incomingAddr(rd, off int) {
	if g.fr.align > 16 {
		g.loadMem(TypeLong, rd, g.frameBase(), g.fr.entrySP)
		g.addImm(rd, rd, off)
		return
	}
	g.addImm(rd, g.frameBase(), g.fr.frameSize+off)
}

func (g *elfGen) emitPrologue(fn *IRFunc) {
	f := g.fr
	g.framed = machoFrame{
		record:   0, // X29 is the stack pointer, where the two registers were stored
		callerSP: f.frameSize,
		slot:     f.entrySP,
		inSlot:   f.align > 16,
	}
	if f.align > 16 {
		g.cb.emit(encADDimm(regX16, regSP, 0))
		g.unwindOp(cfiDefCFA(unwindRegX16, 0))
	}
	g.unwindSubSP(f.frameSize)
	if f.align > 16 {
		g.cb.emit(encADDimm(regX17, regSP, 0))
		g.cb.emit(encANDimmAlign(regSP, regX17, f.align))
	}
	g.cb.emit(encSTP(regFP, regLR, regSP, 0))
	g.unwindAfterSTP()
	g.cb.emit(encADDimm(regFP, regSP, 0)) // FP = SP
	g.unwindAfterFP()
	if f.align > 16 {
		g.storeMem(TypeLong, regX16, regSP, f.entrySP)
		g.unwindOp(cfiDefCFAExpr(append(dwBreg(unwindRegX29, f.entrySP), dwOpDeref)))
	}
	// What an unwinder needs of the frame that is now set up
	// (machounwind.go). It is said here, with the code that makes it so.
	g.framed.prologue = uint64(len(g.cb.instrs)-g.cb.labels[funcLabel(fn.Name)]) * 4

	// A struct returned in memory: X8 holds the caller's destination. Save it
	// before any inner call can clobber it.
	if _, ok := f.offsets["__x8_save"]; ok {
		g.store(regX8, IRAddr{Kind: AddrLocal, Name: "__x8_save"})
	}

	if f.has(nestChain) {
		g.store(chainReg(), IRAddr{Kind: AddrLocal, Name: nestChain})
	}

	var alloc argAllocator
	for i, name := range fn.Params {
		loc := alloc.next(abiArgType(fn.ParamType[i], fn.ParamStructTag[i], g.structDefs))
		if loc.n > 0 {
			g.emitParam(IRAddr{Kind: AddrLocal, Name: name}, fn.ParamType[i], fn.ParamStructTag[i], loc)
		}
	}

	g.fr.named = alloc
	if fn.IsVariadic && !targetSystem.variadicOnStack {
		g.saveVarargs()
	}
}

// emitParam moves an incoming argument to the frame storage of its parameter.
func (g *elfGen) emitParam(dst IRAddr, typ TypeKind, tag string, loc argLoc) {
	x, v := loc.reg, loc.reg
	if loc.onStack {
		x, v = argScratchX, argScratchV
		for i := 0; i < loc.n; i++ {
			switch {
			case loc.fp:
				base, imm := g.incoming(loc.off + i*loc.elem)
				g.fpMove(true, loc.elem, v+i, base, imm)
			case loc.packed > 0:
				base, imm := g.incoming(loc.off)
				g.loadMem(typ, x, base, imm)
			default:
				base, imm := g.incoming(loc.off + 8*i)
				g.mem(encLDRuoff, 8, x+i, base, imm)
			}
		}
	}
	switch {
	case typ == TypeStruct:
		g.aggregateBase(dst, regX9)
		if loc.byRef {
			g.copyBlock(regX9, x, structSize(argTag(tag, g.structDefs), g.structDefs))
			break
		}
		first := x
		if loc.fp {
			first = v
		}
		g.structRegs(false, loc.abiType, first, regX9)
	case loc.fp:
		g.storeFPArg(v, dst, typ)
	case loc.n == 2:
		g.store128(x, x+1, dst)
	default:
		g.extend(x, typ)
		g.store(x, dst)
	}
}

// emitReturn emits IRReturn: the value to its result registers, or to the
// memory X8 pointed to on entry, then the epilogue.
func (g *elfGen) emitReturn(q Quad) {
	typ := g.fn.ReturnType
	switch ret := abiTypeOf(typ, q.StructTag, g.structDefs); {
	case q.Src1.Kind == AddrNone:
		// Reaching the end of main returns 0 (C99 5.1.2.2.3).
		if g.fn.Name == "main" {
			g.cb.emitMOVimm(regX0, 0)
		}
	case q.TypeHint == TypeStruct && q.StructTag != "":
		g.aggregateBase(q.Src1, regX9)
		if ret.byRef {
			g.load(IRAddr{Kind: AddrLocal, Name: "__x8_save"}, regX8)
			g.copyBlock(regX8, regX9, structSize(q.StructTag, g.structDefs))
			break
		}
		g.structRegs(true, ret, 0, regX9)
	case ret.fp:
		g.loadFPArg(q.Src1, 0, typ)
	case ret.n == 2:
		g.load128(q.Src1, regX0, regX1)
	default:
		g.load(q.Src1, regX0)
	}
	g.emitEpilogue()
}
