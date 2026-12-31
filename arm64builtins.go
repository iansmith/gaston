// arm64builtins.go — A64 code for what C has as builtins and extensions:
// variadic arguments, __builtin_setjmp, vector operations and the
// floating-point types of 16 bits.
package main

import (
	"fmt"
	"strconv"
	"strings"
)

// saveVarargs stores the argument registers that named parameters did not use.
func (g *elfGen) saveVarargs() {
	for i := g.fr.named.ngrn; i < 8; i++ {
		g.storeMem(TypeLong, i, g.frameBase(), g.fr.grSave+8*i)
	}
	for i := g.fr.named.nsrn; i < 8; i++ {
		g.fpMove(false, 16, i, g.frameBase(), g.fr.vrSave+16*i)
	}
}

// emitVAStart emits IRVAStart: *Src1 = the state after the named parameters,
// Dst (optional) = address of the first unnamed integer argument.
func (g *elfGen) emitVAStart(q Quad) {
	const tmp = regX10
	named := g.fr.named
	g.load(q.Src1, regX9)
	if targetSystem.variadicOnStack {
		// All of them are on the stack, behind the named ones.
		g.incomingAddr(tmp, named.unnamedStart())
		g.cb.emit(encSTRuoff(tmp, regX9, vaStack))
		if q.Dst.Kind != AddrNone {
			g.store(tmp, q.Dst)
		}
		return
	}
	g.incomingAddr(tmp, named.nsaa)
	g.cb.emit(encSTRuoff(tmp, regX9, vaStack))
	for _, p := range []struct{ field, off int }{
		{vaGrTop, g.fr.grSave + grSaveBytes},
		{vaVrTop, g.fr.vrSave + vrSaveBytes},
	} {
		g.addImm(tmp, g.frameBase(), p.off)
		g.cb.emit(encSTRuoff(tmp, regX9, p.field))
	}
	g.cb.emitMOVimm(tmp, int64(-8*(8-named.ngrn)))
	g.cb.emit(encSTRWuoff(tmp, regX9, vaGrOffs))
	g.cb.emitMOVimm(tmp, int64(-16*(8-named.nsrn)))
	g.cb.emit(encSTRWuoff(tmp, regX9, vaVrOffs))
	if q.Dst.Kind != AddrNone {
		if named.ngrn == 8 {
			g.incomingAddr(tmp, named.nsaa)
		} else {
			g.addImm(tmp, g.frameBase(), g.fr.grSave+8*named.ngrn)
		}
		g.store(tmp, q.Dst)
	}
}

// emitVAArg emits IRVAArg: Dst (for a struct, the frame slot Src2) = the next
// argument of type TypeHint in the va_list that Src1 points to. This is the
// algorithm of "The va_arg() macro" in the AAPCS64.
func (g *elfGen) emitVAArg(q Quad) {
	const (
		ap   = regX9
		offs = regX10
		addr = regX11
		next = regX12
		v    = argScratchV
	)
	t := abiTypeOf(q.TypeHint, q.StructTag, g.structDefs)
	if t.n == 0 {
		return // empty struct
	}
	offField, topField, regBytes := vaGrOffs, vaGrTop, 8
	if t.fp {
		offField, topField, regBytes = vaVrOffs, vaVrTop, 16
	}
	// Members of an HFA lie 16 bytes apart in the save area but are packed on
	// the stack, so each path gathers them itself.
	hfa := t.fp && q.TypeHint == TypeStruct
	id := len(g.cb.instrs)
	stack, done := fmt.Sprintf("va_stack_%d", id), fmt.Sprintf("va_done_%d", id)

	g.load(q.Src1, ap)
	if !targetSystem.variadicOnStack { // else none is in a register
		g.cb.emit(encLDRSWuoff(offs, ap, offField))
		g.cb.emit(encCMPimm0(offs))
		g.cb.emitBcond(condGE, stack)
		if t.align == 16 && !t.fp {
			g.cb.emit(encADDimm(offs, offs, 15))
			g.cb.emit(encANDimmAlign16(offs, offs))
		}
		g.cb.emit(encADDimm(next, offs, t.n*regBytes))
		g.cb.emit(encSTRWuoff(next, ap, offField))
		g.cb.emit(encCMPimm0(next))
		g.cb.emitBcond(condGT, stack)
		g.cb.emit(encLDRuoff(addr, ap, topField))
		g.cb.emit(encADDreg(addr, addr, offs))
		if hfa {
			for i := 0; i < t.n; i++ {
				g.fpMove(true, t.elem, v+i, addr, 16*i)
			}
		}
		g.cb.emitB(done)
	}

	g.cb.defineLabel(stack)
	g.cb.emit(encLDRuoff(addr, ap, vaStack))
	if t.align == 16 {
		g.cb.emit(encADDimm(addr, addr, 15))
		g.cb.emit(encANDimmAlign16(addr, addr))
	}
	g.cb.emit(encADDimm(next, addr, (t.size+7)&^7))
	g.cb.emit(encSTRuoff(next, ap, vaStack))
	if hfa {
		g.structRegs(true, t, v, addr)
	}
	g.cb.defineLabel(done)

	switch {
	case hfa:
		g.aggregateBase(q.Src2, regX10)
		g.structRegs(false, t, v, regX10)
	case q.TypeHint == TypeStruct:
		if t.byRef {
			g.cb.emit(encLDRuoff(addr, addr, 0))
		}
		g.aggregateBase(q.Src2, regX10)
		g.copyBlock(regX10, addr, structSize(q.StructTag, g.structDefs))
	case t.fp:
		g.fpMove(true, t.elem, v, addr, 0)
		g.storeFPArg(v, q.Dst, q.TypeHint)
	case t.n == 2:
		g.cb.emit(encLDRuoff(regX10, addr, 0))
		g.cb.emit(encLDRuoff(regX12, addr, 8))
		g.store128(regX10, regX12, q.Dst)
	default:
		g.cb.emit(encLDRuoff(regX10, addr, 0))
		g.extend(regX10, q.TypeHint)
		g.store(regX10, q.Dst)
	}
}

// emitSetjmpRegs stores the registers that a function preserves in the local
// that q names, or loads them from it: X19 to X28, then D8 to D15, which are
// those that calleeSaved has. It uses X9.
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

// emitSimd emits IRSimd.
func (g *elfGen) emitSimd(q Quad) {
	if stack, _ := g.emitArgs(); stack != 0 {
		panic("elfgen: too many operands of " + q.Extra)
	}
	for _, line := range strings.Split(q.Extra, ";") {
		if line = strings.TrimSpace(line); line != "" {
			g.cb.emit(simdWord(line))
		}
	}
	g.takeResult(q)
}

// halfToDouble makes the double of the value whose representation is in
// register v, and halfFromDouble rounds the double in v to the type t; it
// clears the rest of the register.
func (g *elfGen) halfToDouble(v int, t TypeKind) {
	if t == TypeBF16 {
		g.simdText("shl v%.2s, v%.2s, #16; fcvt d%, s%", v)
		return
	}
	g.simdText("fcvt d%, h%", v)
}

func (g *elfGen) halfFromDouble(v int, t TypeKind) {
	if t == TypeBF16 {
		// To a float with an odd last digit for a value cut off, whose digits
		// are then rounded as an integer, except those of a NaN: add 0x7fff,
		// and 1 more if the last digit that stays is odd.
		g.simdText("fcvtxn s%, d%; fcmeq v30.2s, v%.2s, v%.2s; shl v31.2s, v%.2s, #15; ushr v31.2s, v31.2s, #31; "+
			"movi v29.2s, #0x7f, msl #8; add v31.2s, v31.2s, v29.2s; and v31.8b, v31.8b, v30.8b; add v%.2s, v%.2s, v31.2s; ushr v%.2s, v%.2s, #16", v)
		return
	}
	g.simdText("fcvt h%, d%", v)
}

// simdText emits instructions with v for each "%".
func (g *elfGen) simdText(text string, v int) {
	for _, line := range strings.Split(strings.ReplaceAll(text, "%", strconv.Itoa(v)), "; ") {
		g.cb.emit(simdWord(line))
	}
}

// encLDRHfp and encSTRHfp: LDR and STR Ht, [Xn, #byteOff].
func encLDRHfp(rt, rn, byteOff int) uint32 {
	return 0x7D400000 | uoff(byteOff, 2)<<10 | reg(rn)<<5 | reg(rt)
}

func encSTRHfp(rt, rn, byteOff int) uint32 {
	return 0x7D000000 | uoff(byteOff, 2)<<10 | reg(rn)<<5 | reg(rt)
}
