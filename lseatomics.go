// lseatomics.go — the out-of-line atomic operations and the processor test
// behind them.
//
// An exclusive sequence (LDAXR ... STLXR) fails whenever another processor
// writes to the same exclusive-reservation granule, so a thread whose
// neighbours keep storing there may never complete one: sixteen threads that
// spin on a test-and-set lock next to the counter its holder increments do
// not finish. ARMv8.1 has single instructions for these operations (LSE: CASAL,
// SWPAL, LDADDAL, LDCLRAL, LDEORAL, LDSETAL) that always complete, but a
// program must also run where they do not exist.
//
// gaston does what gcc does by default (-moutline-atomics): compare-and-swap,
// exchange and fetch-and-modify are calls to helpers named as libgcc names
// them, and each helper chooses at run time. The helpers follow libgcc's
// calling convention (lse.S): the operands in x0, x1 and x2, the previous
// value in x0, and nothing else changed but x13 to x17 and the flags. So
// an object of gaston's links against libgcc, and an object of gcc's links
// with gaston's linker, which emits the helpers a program refers to and does
// not define (in both link modes).
//
// The choice is a byte, __aarch64_have_lse_atomics as in libgcc: the linker
// reserves it when a helper or an object refers to it and none defines it, and
// the entry point it emits sets it from the auxiliary vector (AT_HWCAP,
// HWCAP_ATOMICS). A program with its own _start leaves it 0, which selects
// the exclusive sequences.
//
// For macOS there is nothing to choose: every processor that runs it has the
// instructions, no library has the helpers, and clang's code has the
// instructions in line. So has gaston's (system.inlineAtomics): the operands
// are in the registers of the helper, and the instruction stands where the
// call would.
package main

import "fmt"

// lseFlagName is the byte that is 1 when the processor has the LSE
// instructions.
const lseFlagName = "__aarch64_have_lse_atomics"

const regX15 = 15

// The LSE instructions, each with acquire and release semantics (the AL
// forms): Rs is the operand and receives the previous contents of [Xn]; for
// CASAL Rs is the expected value and Rt the new one.
const (
	lseCAS   = 0x08E0FC00 // CASAL Rs, Rt, [Xn]
	lseSWP   = 0x38E08000 // SWPAL Rs, Rt, [Xn]: [Xn] = Rs, Rt = old
	lseLDADD = 0x38E00000 // LDADDAL Rs, Rt, [Xn]: [Xn] += Rs
	lseLDCLR = 0x38E01000 // LDCLRAL: [Xn] &= ^Rs
	lseLDEOR = 0x38E02000 // LDEORAL: [Xn] ^= Rs
	lseLDSET = 0x38E03000 // LDSETAL: [Xn] |= Rs
)

// encLSE encodes one of the instructions above for an object of size bytes.
func encLSE(op uint32, size, rs, rt, rn int) uint32 {
	return op | atomicSize(size) | reg(rs)<<16 | reg(rn)<<5 | reg(rt)
}

// lseOps are the instructions of the operations that have an operand and an
// address, by the name of the operation in a helper's name.
var lseOps = map[string]uint32{"swp": lseSWP, "ldadd": lseLDADD, "ldclr": lseLDCLR, "ldeor": lseLDEOR, "ldset": lseLDSET}

// encLSEOp encodes the instruction that is all of the operation op on size
// bytes, with the registers of the helpers: "cas" has the expected value in
// x0, the new one in x1 and the address in x2; the others have the operand in
// x0 and the address in x1. What the object held is in x0 after it.
func encLSEOp(op string, size int) uint32 {
	if op == "cas" {
		return encLSE(lseCAS, size, regX0, regX1, regX2)
	}
	word, ok := lseOps[op]
	if !ok {
		return encFail("no atomic operation is named %q", op)
	}
	return encLSE(word, size, regX0, regX0, regX1)
}

// encCAS16 is the 16-byte compare-and-swap in one instruction: x0, x1 =
// expected, x2, x3 = new, x4 = address; what the object held is in x0 and x1.
func encCAS16() uint32 { return encCASPAL(regX0, regX2, regX4) }

// encCMPimm encodes CMP Xn, #imm12.
func encCMPimm(rn, imm12 int) uint32 {
	return 0xF100001F | ufield("immediate", imm12, 12)<<10 | reg(rn)<<5
}

// encBIC encodes BIC Xd, Xn, Xm: Xd = Xn &^ Xm.
func encBIC(rd, rn, rm int) uint32 {
	return 0x8A200000 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// lseHelper names the helper gaston calls for an operation ("cas", "swp",
// "ldadd", "ldclr", "ldeor", "ldset") on size bytes: the one with acquire and
// release semantics.
func lseHelper(op string, size int) string {
	return fmt.Sprintf("__aarch64_%s%d_acq_rel", op, size)
}

// lseSizes are the widths that have helpers of every kind. 16 bytes have the
// compare-and-swap alone.
var lseSizes = []int{1, 2, 4, 8}

// lseCAS16Sync is the 16-byte compare-and-swap that the __sync_ builtins on
// __int128 call: x0, x1 = expected, x2, x3 = new, x4 = address; it returns
// what the object held in x0 and x1.
const lseCAS16Sync = "__aarch64_cas16_sync"

const regX14 = 14

// The pair instructions of the 16-byte compare-and-swap.
func encCASPAL(rs, rt, rn int) uint32 { // CASPAL Xs, X(s+1), Xt, X(t+1), [Xn]
	if rs%2 != 0 || rt%2 != 0 {
		return encFail("CASPAL: a pair starts at an even register")
	}
	return 0x4860FC00 | reg(rs)<<16 | reg(rn)<<5 | reg(rt)
}

func encLDAXP(rt, rt2, rn int) uint32 { // LDAXP Xt, Xt2, [Xn]
	return 0xC87F8000 | reg(rt2)<<10 | reg(rn)<<5 | reg(rt)
}

func encSTLXP(rs, rt, rt2, rn int) uint32 { // STLXP Ws, Xt, Xt2, [Xn]
	if rs == rt || rs == rt2 || rs == rn {
		return encFail("STLXP: the status register is an operand")
	}
	return 0xC8208000 | reg(rs)<<16 | reg(rt2)<<10 | reg(rn)<<5 | reg(rt)
}

// lsePrims are the helpers. libgcc has each for five memory orders, and gcc
// calls the one a program asks for. The three weaker ones (_relax, _acq,
// _rel) are further names of the _acq_rel routine here, whose instructions
// order at least as much. _sync, which gcc calls for the __sync_ builtins, is
// a routine of its own: its exclusive sequence ends with a full barrier.
var lsePrims = buildLSEPrims()

func buildLSEPrims() []muslPrim {
	var prims []muslPrim
	add := func(op string, size int, lse, llsc func(cb *codeBuilder, label func(string) string)) {
		for _, sync := range []bool{false, true} {
			sync := sync
			stem := fmt.Sprintf("__aarch64_%s%d", op, size)
			p := muslPrim{name: stem + "_acq_rel", aliases: []string{stem + "_relax", stem + "_acq", stem + "_rel"}}
			if sync {
				p = muslPrim{name: stem + "_sync"}
			}
			label := func(local string) string { return primLabel(p.name, local) }
			p.emit = func(cb *codeBuilder) {
				cb.emitAddr(regX16, addrOfGlobal, lseFlagName)
				cb.emit(encLDRBuoff(regX16, regX16, 0))
				cb.emitCBZ(regX16, label("llsc"))
				lse(cb, label)
				cb.emit(encRET())
				cb.defineLabel(label("llsc"))
				llsc(cb, label)
				if sync {
					cb.emit(encDMBISH())
				}
				cb.emit(encRET())
			}
			prims = append(prims, p)
		}
	}
	// The 16-byte compare-and-swap. A pair that LDAXP reads is one value of
	// the object only if a store of the same sequence succeeds, so when the
	// comparison fails the sequence stores back what it read (as lse.S does
	// from GCC 14 on; the routine of GCC 13 returns the pair unchecked).
	add("cas", 16,
		func(cb *codeBuilder, _ func(string) string) {
			cb.emit(encCAS16())
		},
		func(cb *codeBuilder, label func(string) string) {
			cb.emit(encMOVreg(regX16, regX0))
			cb.emit(encMOVreg(regX17, regX1))
			cb.defineLabel(label("retry"))
			cb.emit(encLDAXP(regX0, regX1, regX4))
			cb.emit(encCMPreg(regX0, regX16))
			cb.emit(encCCMP(regX1, regX17, 0, condEQ))
			cb.emit(encCSEL(regX15, regX2, regX0, condEQ))
			cb.emit(encCSEL(regX14, regX3, regX1, condEQ))
			cb.emit(encSTLXP(regX13, regX15, regX14, regX4))
			cb.emitCBNZ(regX13, label("retry"))
		})
	for _, size := range lseSizes {
		size := size
		// x0 = expected, x1 = new, x2 = address; returns what the object held.
		add("cas", size,
			func(cb *codeBuilder, _ func(string) string) {
				cb.emit(encLSEOp("cas", size))
			},
			func(cb *codeBuilder, label func(string) string) {
				// The comparison is with the object's bytes only, and LDAXR
				// zero-extends them.
				switch size {
				case 1:
					cb.emit(encUBFM(regX16, regX0, 0, 7))
				case 2:
					cb.emit(encUBFM(regX16, regX0, 0, 15))
				case 4:
					cb.emit(encMOVregW(regX16, regX0))
				default:
					cb.emit(encMOVreg(regX16, regX0))
				}
				cb.defineLabel(label("retry"))
				cb.emit(encLDAXRn(size, regX0, regX2))
				cb.emit(encCMPreg(regX0, regX16))
				cb.emitBcond(condNE, label("done"))
				cb.emit(encSTLXRn(size, regX17, regX1, regX2))
				cb.emitCBNZ(regX17, label("retry"))
				cb.defineLabel(label("done"))
			})
		// x0 = new, x1 = address; returns what the object held.
		add("swp", size,
			func(cb *codeBuilder, _ func(string) string) {
				cb.emit(encLSEOp("swp", size))
			},
			func(cb *codeBuilder, label func(string) string) {
				cb.emit(encMOVreg(regX16, regX0))
				cb.defineLabel(label("retry"))
				cb.emit(encLDAXRn(size, regX0, regX1))
				cb.emit(encSTLXRn(size, regX17, regX16, regX1))
				cb.emitCBNZ(regX17, label("retry"))
			})
		// x0 = operand, x1 = address; returns what the object held.
		for _, m := range []struct {
			op      string
			combine func(rd, rn, rm int) uint32
		}{
			{"ldadd", encADDreg},
			{"ldclr", encBIC},
			{"ldeor", encEOR},
			{"ldset", encORR},
		} {
			m := m
			add(m.op, size,
				func(cb *codeBuilder, _ func(string) string) {
					cb.emit(encLSEOp(m.op, size))
				},
				func(cb *codeBuilder, label func(string) string) {
					cb.emit(encMOVreg(regX16, regX0))
					cb.defineLabel(label("retry"))
					cb.emit(encLDAXRn(size, regX0, regX1))
					cb.emit(m.combine(regX17, regX0, regX16))
					cb.emit(encSTLXRn(size, regX15, regX17, regX1))
					cb.emitCBNZ(regX15, label("retry"))
				})
		}
	}
	return prims
}

// selectLSEPrims returns the helpers that objs refer to and do not define.
func selectLSEPrims(objs []*objFile) []muslPrim {
	defined, referenced := linkNames(objs)
	var out []muslPrim
	for _, p := range lsePrims {
		for _, name := range p.symbols() {
			if referenced[name] && !defined[name] {
				out = append(out, p)
				break
			}
		}
	}
	return out
}

// lseFlagWanted reports whether the linker is to supply the flag: a helper of
// its own or an object refers to it, and no object defines it.
func lseFlagWanted(objs []*objFile, helpers []muslPrim) bool {
	defined, referenced := linkNames(objs)
	return !defined[lseFlagName] && (len(helpers) > 0 || referenced[lseFlagName])
}

// linkNames returns the names objs define and those they refer to without
// defining them.
func linkNames(objs []*objFile) (defined, referenced map[string]bool) {
	defined, referenced = map[string]bool{}, map[string]bool{}
	for _, obj := range objs {
		for _, sym := range obj.syms {
			if isLinkableDef(sym) {
				defined[sym.name] = true
			} else if isUndefRef(sym) {
				referenced[sym.name] = true
			}
		}
	}
	return defined, referenced
}

// Of the auxiliary vector: the entry that holds the processor's features and
// the bit for the LSE instructions (Linux, asm/hwcap.h).
const (
	auxHWCAP        = 16
	hwcapAtomicsBit = 8
)

// emitLSEInit sets the flag. It is the first code of the entry point: SP
// points at argc, which argv and its null pointer, the environment and its
// null pointer, and then the auxiliary vector follow, pairs of a type and a
// value up to type 0. It uses x9, x10 and x11.
func emitLSEInit(cb *codeBuilder) {
	label := func(local string) string { return primLabel(lseFlagName, local) }
	cb.emit(encLDRuoff(regX9, regSP, 0)) // argc
	cb.emit(encADDimm(regX10, regSP, 16))
	cb.emit(encLSLimm(regX9, regX9, 3))
	cb.emit(encADDreg(regX10, regX10, regX9)) // the environment
	cb.defineLabel(label("env"))
	cb.emit(encLDRpost(regX9, regX10, 8))
	cb.emitCBNZ(regX9, label("env"))
	cb.defineLabel(label("aux"))
	cb.emit(encLDPpost(regX9, regX11, regX10, 16))
	cb.emitCBZ(regX9, label("done")) // no such entry: the flag stays 0
	cb.emit(encCMPimm(regX9, auxHWCAP))
	cb.emitBcond(condNE, label("aux"))
	cb.emit(encUBFM(regX11, regX11, hwcapAtomicsBit, hwcapAtomicsBit)) // that bit alone
	cb.emitAddr(regX9, addrOfGlobal, lseFlagName)
	cb.emit(encSTRBuoff(regX11, regX9, 0))
	cb.defineLabel(label("done"))
}

// withLSEInit returns prims with an entry point that sets the flag first.
func withLSEInit(prims []muslPrim) []muslPrim {
	out := append([]muslPrim(nil), prims...)
	for i, p := range out {
		if p.name == muslEntry {
			body := p.emit
			out[i].emit = func(cb *codeBuilder) {
				emitLSEInit(cb)
				body(cb)
			}
		}
	}
	return out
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
