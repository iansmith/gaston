// arm64atomics.go — A64 code of the atomic operations (atomics.go).
//
// Loads and stores are LDAR and STLR. Exchange, fetch-and-modify and
// compare-and-swap are calls to the helpers gcc calls by default (lseatomics.go),
// which use the ARMv8.1 instructions where the processor has them and
// otherwise a loop of LDAXR, the operation, STLXR and a branch back if the
// store did not take place; NAND, which has no instruction, is that loop
// inline. Between LDAXR and STLXR there are only register operations and
// branches.
package main

import "fmt"

// atomicSize is the size field of an exclusive or ordered access.
func atomicSize(size int) uint32 {
	switch size {
	case 1:
		return 0 << 30
	case 2:
		return 1 << 30
	case 4:
		return 2 << 30
	case 8:
		return 3 << 30
	}
	return encFail("atomic access of %d bytes", size)
}

// encLDAXRn encodes LDAXR{B,H} Wt, [Xn], LDAXR Wt, [Xn] or LDAXR Xt, [Xn]:
// the load of size bytes that starts an exclusive sequence; it zero-extends.
func encLDAXRn(size, rt, rn int) uint32 {
	return 0x085FFC00 | atomicSize(size) | reg(rn)<<5 | reg(rt)
}

// encSTLXRn encodes STLXR{B,H} Ws, Wt, [Xn] and its 4 and 8 byte forms: the
// store that ends an exclusive sequence. Ws receives 0 if it took place, else
// 1; it must differ from Rt and Xn.
func encSTLXRn(size, rs, rt, rn int) uint32 {
	if rs == rt || rs == rn {
		return encFail("STLXR: the status register is an operand")
	}
	return 0x0800FC00 | atomicSize(size) | reg(rs)<<16 | reg(rn)<<5 | reg(rt)
}

// encLDARn encodes LDAR{B,H} Wt, [Xn] and its 4 and 8 byte forms.
func encLDARn(size, rt, rn int) uint32 {
	return 0x08DFFC00 | atomicSize(size) | reg(rn)<<5 | reg(rt)
}

// encSTLRn encodes STLR{B,H} Wt, [Xn] and its 4 and 8 byte forms.
func encSTLRn(size, rt, rn int) uint32 {
	return 0x089FFC00 | atomicSize(size) | reg(rn)<<5 | reg(rt)
}

// emitAtomic emits IRAtomicLoad, IRAtomicStore, IRAtomicRMW, IRAtomicCAS and
// IRBarrier. Exchange, fetch-and-modify and compare-and-swap are calls to the
// helpers of lseatomics.go, which leave the previous value in x0, or the
// instructions that those helpers choose (emitAtomicOp). Where an
// exclusive sequence is inline, the operands are in registers before it
// starts: a load or store inside one could end it every time.
func (g *elfGen) emitAtomic(q Quad) {
	if q.Op == IRBarrier {
		g.cb.emit(encDMBISH())
		return
	}
	if q.Op == IRAtomicCAS && is128(q.TypeHint) {
		// x0, x1 = expected, x2, x3 = new, x4 = address; the result is in x0
		// and x1, with the ordering of the __sync_ forms.
		g.load128(q.Dst, regX0, regX1)
		g.load128(q.Src2, regX2, regX3)
		g.load(q.Src1, regX4)
		g.emitCAS16()
		g.store128(regX0, regX1, q.Dst)
		return
	}
	size := memSize(q.TypeHint)
	switch q.Op {
	case IRAtomicLoad:
		g.load(q.Src1, regX1)
		g.cb.emit(encLDARn(size, regX0, regX1))

	case IRAtomicStore:
		g.load(q.Dst, regX1)
		g.load(q.Src1, regX2)
		g.cb.emit(encSTLRn(size, regX2, regX1))
		return

	case IRAtomicRMW:
		g.load(q.Src1, regX1)
		if q.Extra == "nand" {
			// No instruction does this, so no helper either (as in gcc).
			g.load(q.Src2, regX2)
			retry := g.newLabel()
			g.cb.defineLabel(retry)
			g.cb.emit(encLDAXRn(size, regX0, regX1))
			g.cb.emit(encAND(regX3, regX0, regX2))
			g.cb.emit(encMVN(regX3, regX3))
			g.cb.emit(encSTLXRn(size, regX4, regX3, regX1))
			g.cb.emitCBNZ(regX4, retry)
			break
		}
		// The helpers take the operand in x0 and the address in x1.
		g.load(q.Src2, regX0)
		switch q.Extra {
		case "xchg":
			g.emitAtomicOp("swp", size)
		case "add":
			g.emitAtomicOp("ldadd", size)
		case "sub":
			g.cb.emit(encNEG(regX0, regX0))
			g.emitAtomicOp("ldadd", size)
		case "or":
			g.emitAtomicOp("ldset", size)
		case "xor":
			g.emitAtomicOp("ldeor", size)
		case "and":
			g.cb.emit(encMVN(regX0, regX0))
			g.emitAtomicOp("ldclr", size) // clears the bits set in x0
		default:
			panic(fmt.Sprintf("elfgen: atomic operation %q in %s", q.Extra, g.fn.Name))
		}

	case IRAtomicCAS:
		// x0 = expected, x1 = new, x2 = address; the helper compares the
		// object's bytes only.
		g.load(q.Src1, regX2)
		g.load(q.Dst, regX0)
		g.load(q.Src2, regX1)
		g.emitAtomicOp("cas", size)
	}
	g.extend(regX0, q.TypeHint)
	g.store(regX0, q.Dst)
}

// emitAtomicOp emits the operation op on size bytes: the call of its
// helper, or the instruction itself for a system whose processors all have
// it.
func (g *elfGen) emitAtomicOp(op string, size int) {
	if targetSystem.inlineAtomics {
		g.cb.emit(encLSEOp(op, size))
		return
	}
	g.emitHelperCall(lseHelper(op, size))
}

// emitCAS16 emits the 16-byte compare-and-swap of the __sync_ builtins, in
// the registers of encCAS16. The helper has the barrier of those forms after
// its exclusive sequence; the instruction needs none.
func (g *elfGen) emitCAS16() {
	if targetSystem.inlineAtomics {
		g.cb.emit(encCAS16())
		return
	}
	g.emitHelperCall(lseCAS16Sync)
}

// emitHelperCall emits the call of the helper name.
func (g *elfGen) emitHelperCall(name string) {
	if g.isObjMode && !g.localFuncs[name] {
		g.cb.emitBLextern(name)
	} else {
		g.cb.emitBL(name)
	}
}
