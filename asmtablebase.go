package main

import "strings"

// asmtablebase.go — the general instructions that are not in asmtable.go:
// branches, system instructions, loads and stores of more kinds, and the
// extensions of the architecture that work on general registers.

// regs puts the registers of the operands into Rd, Rn, Rm and Ra, in that order.
func regs(word uint32) func(asmArgs) uint32 {
	places := [...]int{0, 5, 16, 10}
	return func(a asmArgs) uint32 {
		w := word
		for i := range a.ops {
			w |= reg(a.r(i)) << places[i]
		}
		return w
	}
}

// field puts the operand i, an unsigned number of so many bits, at a place.
func (a asmArgs) field(i, width, shift int) uint32 {
	if a.ops[i].imm != int64(int(a.ops[i].imm)) {
		return encFail("operand %d", a.ops[i].imm)
	}
	return ufield("operand", a.n(i), width) << shift
}

// immOnly is an instruction with one number.
func immOnly(word uint32, width, shift int) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 { return word | a.field(0, width, shift) }
}

// jump is a branch whose last operand is where to.
func jump(word, typ uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		last := len(a.ops) - 1
		a.target(last, typ)
		if last > 0 {
			return a.pick(word|1<<31, word) | reg(a.r(0))
		}
		return word
	}
}

// testBit is Rt, #bit, label.
func testBit(word uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		n := a.n(1)
		if n < 0 || n >= a.width() {
			return encFail("bit %d of a %d-bit register", n, a.width())
		}
		a.target(2, rAArch64TstBr14)
		return word | uint32(n>>5)<<31 | uint32(n&31)<<19 | reg(a.r(0))
	}
}

func addressOf(word, typ uint32, pick func(r *asmRelocOp) uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		if a.ops[1].rel != "" {
			a.operator(a.ops[1], pick)
		} else if a.target(1, typ); typ == rAArch64AdrPrelPgHi21 && a.ops[1].expr == nil {
			// A number is the distance.
			a.fix.rtype = 0
			d := a.ops[1].imm
			if d&0xFFF != 0 || d < -1<<32 || d >= 1<<32 {
				return encFail("distance %d", d)
			}
			p := uint32(d >> 12)
			return word | p&3<<29 | p>>2&0x7FFFF<<5 | reg(a.r(0))
		}
		return word | reg(a.r(0))
	}
}

// literal is a load from an address near the instruction.
func literal(word uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		if a.ops[1].rel != "" {
			a.operator(a.ops[1], func(r *asmRelocOp) uint32 { return r.literal })
		} else {
			a.target(1, rAArch64LdPrelLo19)
		}
		return word | reg(a.r(0))
	}
}

// movReloc is Rd, #:operator:symbol.
func movReloc(word uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		r := a.operator(a.ops[1], func(r *asmRelocOp) uint32 { return r.movw })
		if r.shift >= a.width() {
			return encFail("':%s:' of a %d-bit register", a.ops[1].rel, a.width())
		}
		return a.sized(word | uint32(r.shift/16)<<21 | reg(a.r(0)))
	}
}

// addReloc is Rd, Rn, #:operator:symbol.
func addReloc(a asmArgs) uint32 {
	a.operator(a.ops[2], func(r *asmRelocOp) uint32 { return r.add })
	word := uint32(0x91000000)
	if a.ops[2].rel == "tprel_hi12" { // with as only this one implies the shift
		word |= 1 << 22
	}
	if strings.HasPrefix(a.ops[2].rel, "@") && (a.opt(3) != nil || a.width() != 64) {
		// As an assembler for macOS has it.
		return encFail("'%s' is added to a 64-bit register, without a shift", asmRelName(a.ops[2].rel))
	}
	if s := a.opt(3); s != nil {
		if s.imm != 0 && s.imm != 12 || s.imm == 0 && word&(1<<22) != 0 {
			return encFail("the shift of an immediate is lsl #0 or lsl #12")
		}
		word |= uint32(s.imm/12) << 22
	}
	return a.sized(word | reg(a.r(1))<<5 | reg(a.r(0)))
}

// condCompare is Rn, Rm or #n, #nzcv, cond.
func condCompare(op uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		word := op | reg(a.r(0))<<5 | a.field(2, 4, 0) | cond4(asmConds[a.ops[3].name])<<12
		if a.ops[1].kind == opndImm {
			return a.sized(word | 1<<11 | a.field(1, 5, 16))
		}
		return a.sized(word | reg(a.r(1))<<16)
	}
}

// memOffset is Rt, [Xn{, #n}] with a signed offset of 9 bits and no other form.
func memOffset(op uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		m := a.address(1)
		return op | sfield("offset", int(m.imm), 1, 9)<<12 | reg(m.reg)<<5 | a.dataReg(0)
	}
}

// dataReg is the register that a load or store has first, or the operation of
// a prefetch.
func (a asmArgs) dataReg(i int) uint32 {
	switch a.ops[i].kind {
	case opndImm:
		return a.field(i, 5, 0)
	case opndName:
		return prefetch(a.ops[i].name)
	}
	return reg(a.r(i))
}

// prefetch is the number of an operation of prfm: pldl1keep and so on.
func prefetch(name string) uint32 {
	for i, kind := range []string{"pld", "pli", "pst"} {
		for j, level := range []string{"l1", "l2", "l3", "slc"} {
			for k, policy := range []string{"keep", "strm"} {
				if name == kind+level+policy {
					return uint32(i<<3 | j<<1 | k)
				}
			}
		}
	}
	return encFail("prefetch operation '%s'", name)
}

// address returns the operand [Xn{, #n}].
func (a asmArgs) address(i int) asmOpnd {
	m := a.ops[i]
	if m.index != nil || m.pre || m.expr != nil || m.reg == regXZR && !m.sp {
		encFail("address")
	}
	return m
}

// base is the same without an offset.
func (a asmArgs) base(i int) uint32 {
	m := a.address(i)
	if m.imm != 0 {
		encFail("this address has no offset")
	}
	return reg(m.reg) << 5
}

// memPairPlain is a pair of registers at [Xn], with the register of the status
// first for a store.
func memPairPlain(op uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		last := len(a.ops) - 1
		t := a.ops[last-1]
		word := op | a.base(last) | reg(t.reg)<<10 | reg(a.r(last-2))
		if last == 3 {
			word |= reg(a.r(0)) << 16
		} else {
			word |= 31 << 16
		}
		if t.wide {
			word |= 1 << 30
		}
		return word
	}
}

// atomic is Rs, Rt, [Xn] for one size of access; with 64-bit registers size is 3.
func atomic(op uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		return a.pick(op|1<<30, op) | reg(a.r(0))<<16 | a.base(2) | reg(a.r(1))
	}
}

// casPair is Xs, Xs+1, Xt, Xt+1, [Xn].
func casPair(op uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		s, t := a.r(0), a.r(2)
		if s%2 != 0 || t%2 != 0 || a.r(1) != s+1 || a.r(3) != t+1 {
			return encFail("the registers are pairs, an even one and the next")
		}
		return a.pick(op|1<<30, op) | reg(s)<<16 | a.base(4) | reg(t)
	}
}

// ── system instructions ─────────────────────────────────────────────────────

// crField reads c0 to c15.
func (a asmArgs) crField(i int) uint32 {
	n, ok := asmRegNumber(strings.TrimPrefix(a.ops[i].name, "c"))
	if !ok || a.ops[i].name[0] != 'c' || n > 15 {
		return encFail("'%s' is not c0 to c15", a.ops[i].name)
	}
	return uint32(n)
}

// sysOp is #op1, Cn, Cm, #op2 from operand i on.
func (a asmArgs) sysOp(i int) uint32 {
	return a.field(i, 3, 16) | a.crField(i+1)<<12 | a.crField(i+2)<<8 | a.field(i+3, 3, 5)
}

func sysInst(a asmArgs) uint32 {
	word := 0xD5080000 | a.sysOp(0)
	if len(a.ops) == 5 {
		return word | reg(a.r(4))
	}
	return word | regXZR
}

// sysAlias is ic, dc, at or tlbi: a name for the operands of sys, and a register
// if the operation has an address.
func sysAlias(kind string) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		op, ok := asmSysOps()[kind+" "+a.ops[0].name]
		if !ok {
			return encFail("operation '%s'", a.ops[0].name)
		}
		if op.reg != (len(a.ops) == 2) {
			if op.reg {
				return encFail("'%s' needs a register", a.ops[0].name)
			}
			return encFail("'%s' has no register", a.ops[0].name)
		}
		if op.reg {
			return 0xD5080000 | op.word | reg(a.r(1))
		}
		return 0xD5080000 | op.word | regXZR
	}
}

// sysReg returns the field of a system register, by name or as s3_0_c1_c2_3.
func sysReg(name string) uint32 {
	if n, ok := asmSysRegs()[name]; ok {
		return n | 1<<20
	}
	if parts := strings.Split(name, "_"); len(parts) == 5 && name[0] == 's' && len(parts[2]) > 1 && len(parts[3]) > 1 && parts[2][0] == 'c' && parts[3][0] == 'c' {
		op0, ok0 := asmRegNumber(parts[0][1:])
		op1, ok1 := asmRegNumber(parts[1])
		cn, ok2 := asmRegNumber(parts[2][1:])
		cm, ok3 := asmRegNumber(parts[3][1:])
		op2, ok4 := asmRegNumber(parts[4])
		if ok0 && ok1 && ok2 && ok3 && ok4 && op0 < 4 && op1 < 8 && cn < 16 && cm < 16 && op2 < 8 {
			return uint32(op0<<19 | op1<<16 | cn<<12 | cm<<8 | op2<<5)
		}
	}
	return encFail("system register '%s'", name)
}

func readSysReg(a asmArgs) uint32  { return 0xD5200000 | sysReg(a.ops[1].name) | reg(a.r(0)) }
func writeSysReg(a asmArgs) uint32 { return 0xD5000000 | sysReg(a.ops[0].name) | reg(a.r(1)) }

// asmPStates are the fields of the state that msr sets to a number: op1 and op2,
// and the bits that the number has. With op1<<3|op2 above 0xFF, CRm has more.
var asmPStates = map[string]struct{ op1, op2, bits, crm int }{
	"spsel": {0, 5, 1, 0}, "daifset": {3, 6, 4, 0}, "daifclr": {3, 7, 4, 0}, "uao": {0, 3, 1, 0}, "pan": {0, 4, 1, 0},
	"dit": {3, 2, 1, 0}, "ssbs": {3, 1, 1, 0}, "tco": {3, 4, 1, 0}, "allint": {1, 0, 1, 0},
	"svcrsm": {3, 3, 1, 2}, "svcrza": {3, 3, 1, 4}, "svcrsmza": {3, 3, 1, 6},
}

func writePState(a asmArgs) uint32 {
	p, ok := asmPStates[a.ops[0].name]
	if !ok {
		return encFail("'%s' is not set to a number", a.ops[0].name)
	}
	return 0xD500401F | uint32(p.op1)<<16 | uint32(p.op2)<<5 | uint32(p.crm)<<8 | a.field(1, p.bits, 8)
}

func asmRowsBase() []asmRow {
	exact := func(name, form string, word uint32) asmRow { return asmRow{name, form, regs(word)} }
	rows := []asmRow{
		{"b", "label", jump(0x14000000, rAArch64Jump26)},
		{"bl", "label", jump(0x94000000, rAArch64Call26)},
		{"cbz", "r,label", jump(0x34000000, rAArch64CondBr19)},
		{"cbnz", "r,label", jump(0x35000000, rAArch64CondBr19)},
		{"tbz", "r,#,label", testBit(0x36000000)},
		{"tbnz", "r,#,label", testBit(0x37000000)},
		{"br", "x", func(a asmArgs) uint32 { return 0xD61F0000 | reg(a.r(0))<<5 }},
		{"blr", "x", func(a asmArgs) uint32 { return 0xD63F0000 | reg(a.r(0))<<5 }},
		{"ret", "", fixed(encRET())},
		{"ret", "x", func(a asmArgs) uint32 { return 0xD65F0000 | reg(a.r(0))<<5 }},
		{"eret", "", fixed(0xD69F03E0)},
		{"drps", "", fixed(0xD6BF03E0)},
		{"svc", "#", immOnly(0xD4000001, 16, 5)},
		{"hvc", "#", immOnly(0xD4000002, 16, 5)},
		{"smc", "#", immOnly(0xD4000003, 16, 5)},
		{"brk", "#", immOnly(0xD4200000, 16, 5)},
		{"hlt", "#", immOnly(0xD4400000, 16, 5)},
		{"udf", "#", immOnly(0, 16, 0)},
		{"dcps1", "", fixed(0xD4A00001)},
		{"dcps2", "", fixed(0xD4A00002)},
		{"dcps3", "", fixed(0xD4A00003)},
		{"dcps1", "#", immOnly(0xD4A00001, 16, 5)},
		{"dcps2", "#", immOnly(0xD4A00002, 16, 5)},
		{"dcps3", "#", immOnly(0xD4A00003, 16, 5)},

		{"adr", "x,label", addressOf(0x10000000, rAArch64AdrPrelLo21, func(r *asmRelocOp) uint32 { return r.adr })},
		{"adrp", "x,label", addressOf(0x90000000, rAArch64AdrPrelPgHi21, func(r *asmRelocOp) uint32 { return r.adrp })},
		{"ldr", "x,label", literal(0x58000000)},
		{"ldr", "w,label", literal(0x18000000)},
		{"ldrsw", "x,label", literal(0x98000000)},
		{"ldr", "S,label", literal(0x1C000000)},
		{"ldr", "D,label", literal(0x5C000000)},
		{"ldr", "Q,label", literal(0x9C000000)},
		{"prfm", "name,label", prefetchLiteral},
		{"prfm", "#,label", prefetchLiteral},
		{"add", "s,s,:#,shift?", addReloc},
		{"movz", "r,:#", movReloc(0xD2800000)},
		{"movn", "r,:#", movReloc(0x92800000)},
		{"movk", "r,:#", movReloc(0xF2800000)},
		{"mov", "s,#", at(logicalImm(0xB2000000), 0, -1, 1)},

		{"bfc", "r,#,#", at(insert(opBFM), 0, -1, 1, 2)},
		{"sbfm", "r,r,#,#", func(a asmArgs) uint32 { return bitfield(opSBFM, a, a.n(2), a.n(3)) }},
		{"bfm", "r,r,#,#", func(a asmArgs) uint32 { return bitfield(opBFM, a, a.n(2), a.n(3)) }},
		{"ubfm", "r,r,#,#", func(a asmArgs) uint32 { return bitfield(opUBFM, a, a.n(2), a.n(3)) }},
		{"uxtb", "x,w", narrow32(8)}, {"uxth", "x,w", narrow32(16)}, {"uxtw", "x,w", func(a asmArgs) uint32 { return 0x2A0003E0 | reg(a.r(1))<<16 | reg(a.r(0)) }},
		{"lslv", "r,r,r", three(encLSLV)},
		{"lsrv", "r,r,r", three(encLSRV)},
		{"asrv", "r,r,r", three(encASRV)},
		{"rorv", "r,r,r", three(op3(0x9AC02C00))},
		{"rev64", "x,x", regs(0xDAC00C00)},
		{"bic", "s,r,#", inverted(0x92000000)},
		{"ccmp", "r,r,#,cond", condCompare(0xFA400000)},
		{"ccmp", "r,#,#,cond", condCompare(0xFA400000)},
		{"ccmn", "r,r,#,cond", condCompare(0xBA400000)},
		{"ccmn", "r,#,#,cond", condCompare(0xBA400000)},

		{"prfm", "name,mem", prefetchMem}, {"prfm", "#,mem", prefetchMem},
		{"prfum", "name,mem", memOffset(0xF8800000)}, {"prfum", "#,mem", memOffset(0xF8800000)},
		{"ldpsw", "x,x,mem,#?", func(a asmArgs) uint32 {
			return pairOffset(a, 0x69400000|reg(a.r(1))<<10|reg(a.ops[2].reg)<<5|reg(a.r(0)), 4)
		}},
		{"ldnp", "r,r,mem", noTemporal(memPair(0x28400000))},
		{"stnp", "r,r,mem", noTemporal(memPair(0x28000000))},
		{"ldxp", "r,r,mem", memPairPlain(0x88600000)},
		{"ldaxp", "r,r,mem", memPairPlain(0x88608000)},
		{"stxp", "w,r,r,mem", memPairPlain(0x88200000)},
		{"stlxp", "w,r,r,mem", memPairPlain(0x88208000)},

		// System instructions.
		{"hint", "#", immOnly(0xD503201F, 7, 5)},
		{"clrex", "", fixed(0xD5033F5F)}, {"clrex", "#", immOnly(0xD503305F, 4, 8)},
		{"sb", "", fixed(0xD50330FF)}, {"ssbb", "", fixed(0xD503309F)}, {"pssbb", "", fixed(0xD503349F)},
		{"cfinv", "", fixed(0xD500401F)}, {"xaflag", "", fixed(0xD500403F)}, {"axflag", "", fixed(0xD500405F)},
		{"psb", "name", onlyName("csync", 0xD503223F)}, {"tsb", "name", onlyName("csync", 0xD503225F)},
		{"bti", "", fixed(0xD503241F)}, {"bti", "name", func(a asmArgs) uint32 {
			n, ok := map[string]uint32{"c": 0x40, "j": 0x80, "jc": 0xC0}[a.ops[0].name]
			if !ok {
				return encFail("'%s' is not c, j or jc", a.ops[0].name)
			}
			return 0xD503241F | n
		}},
		{"mrs", "x,name", readSysReg}, {"msr", "name,x", writeSysReg}, {"msr", "name,#", writePState},
		{"sys", "#,name,name,#,x?", sysInst},
		{"sysl", "x,#,name,name,#", func(a asmArgs) uint32 { return 0xD5280000 | a.sysOp(1) | reg(a.r(0)) }},
		{"ic", "name,x?", sysAlias("ic")}, {"dc", "name,x?", sysAlias("dc")},
		{"at", "name,x?", sysAlias("at")}, {"tlbi", "name,x?", sysAlias("tlbi")},
		{"wfet", "x", regs(0xD5031000)}, {"wfit", "x", regs(0xD5031020)},
		{"tstart", "x", regs(0xD5233060)}, {"ttest", "x", regs(0xD5233160)}, {"tcommit", "", fixed(0xD503307F)}, {"tcancel", "#", immOnly(0xD4600000, 16, 5)},

		// Flags (FlagM).
		{"setf8", "w", func(a asmArgs) uint32 { return 0x3A00080D | reg(a.r(0))<<5 }},
		{"setf16", "w", func(a asmArgs) uint32 { return 0x3A00480D | reg(a.r(0))<<5 }},
		{"rmif", "x,#,#", func(a asmArgs) uint32 { return 0xBA000400 | reg(a.r(0))<<5 | a.field(1, 6, 15) | a.field(2, 4, 0) }},

		// CRC32.
		exact("crc32b", "w,w,w", 0x1AC04000), exact("crc32h", "w,w,w", 0x1AC04400), exact("crc32w", "w,w,w", 0x1AC04800), exact("crc32x", "w,w,x", 0x9AC04C00),
		exact("crc32cb", "w,w,w", 0x1AC05000), exact("crc32ch", "w,w,w", 0x1AC05400), exact("crc32cw", "w,w,w", 0x1AC05800), exact("crc32cx", "w,w,x", 0x9AC05C00),

		// Pointer authentication.
		exact("xpaci", "x", 0xDAC143E0), exact("xpacd", "x", 0xDAC147E0), exact("pacga", "x,x,xs", 0x9AC03000),
		{"retaa", "", fixed(0xD65F0BFF)}, {"retab", "", fixed(0xD65F0FFF)}, {"eretaa", "", fixed(0xD69F0BFF)}, {"eretab", "", fixed(0xD69F0FFF)},
		{"ldraa", "x,mem", loadAuthenticated(0xF8200400)}, {"ldrab", "x,mem", loadAuthenticated(0xF8A00400)},

		// Memory tagging.
		exact("irg", "xs,xs,x", 0x9AC01000), exact("irg", "xs,xs", 0x9ADF1000), exact("gmi", "x,xs,x", 0x9AC01400), exact("subp", "x,xs,xs", 0x9AC00000), exact("subps", "x,xs,xs", 0xBAC00000),
		{"cmpp", "xs,xs", func(a asmArgs) uint32 { return 0xBAC0001F | reg(a.r(0))<<5 | reg(a.r(1))<<16 }},
		{"addg", "xs,xs,#,#", tagAdd(0x91800000)}, {"subg", "xs,xs,#,#", tagAdd(0xD1800000)},
		{"ldg", "x,mem", func(a asmArgs) uint32 {
			m := a.address(1)
			return 0xD9600000 | sfield("offset", int(m.imm), 16, 9)<<12 | reg(m.reg)<<5 | reg(a.r(0))
		}},
		{"stgp", "x,x,mem,#?", func(a asmArgs) uint32 {
			return pairOffset(a, 0x69000000|reg(a.r(1))<<10|reg(a.ops[2].reg)<<5|reg(a.r(0)), 16)
		}},
	}
	for i, name := range []string{"stg", "stzg", "st2g", "stz2g"} {
		op := 0xD9200800 | uint32(i)<<22
		rows = append(rows, asmRow{name, "xs,mem,#?", func(a asmArgs) uint32 {
			m, off, word := a.ops[1], a.ops[1].imm, op
			switch post := a.opt(2); {
			case m.index != nil, m.expr != nil, m.reg == regXZR && !m.sp, post != nil && (m.hasImm || m.pre):
				return encFail("address")
			case post != nil:
				word, off = word^0xC00, post.imm
			case m.pre:
				word |= 0x400
			}
			return word | sfield("offset", int(off), 16, 9)<<12 | reg(m.reg)<<5 | reg(a.r(0))
		}})
	}
	for name, n := range map[string]uint32{
		"yield": 1, "wfe": 2, "wfi": 3, "sev": 4, "sevl": 5, "dgh": 6, "xpaclri": 7, "pacia1716": 8, "pacib1716": 10, "autia1716": 12, "autib1716": 14,
		"esb": 16, "csdb": 20, "clearbhb": 22, "paciaz": 24, "paciasp": 25, "pacibz": 26, "pacibsp": 27, "autiaz": 28, "autiasp": 29, "autibz": 30, "autibsp": 31,
	} {
		rows = append(rows, asmRow{name, "", fixed(0xD503201F | n<<5)})
	}
	for i, name := range []string{"pacia", "pacib", "pacda", "pacdb", "autia", "autib", "autda", "autdb"} {
		op := 0xDAC10000 | uint32(i)<<10
		rows = append(rows, exact(name, "x,xs", op), exact(name[:4]+"z"+name[4:], "x", op|0x23E0))
	}
	for i, name := range []string{"braa", "brab"} {
		for _, form := range []struct {
			name string
			word uint32
		}{{name, 0xD71F0800}, {"bl" + name[1:], 0xD73F0800}} {
			word := form.word | uint32(i)<<10
			branch := func(a asmArgs) uint32 { return word | reg(a.r(0))<<5 | reg(a.r(1)) }
			rows = append(rows, asmRow{form.name, "x,xs", branch},
				asmRow{form.name + "z", "x", func(a asmArgs) uint32 { return word&^(1<<24) | reg(a.r(0))<<5 | 31 }})
		}
	}
	for name, n := range asmConds {
		rows = append(rows, asmRow{"bc." + name, "label", jump(0x54000010|uint32(n), rAArch64CondBr19)})
		for _, b := range []string{"b.", "b"} {
			if name == "al" && b == "b" || name == "nv" && b == "b" {
				continue
			}
			rows = append(rows, asmRow{b + name, "label", jump(0x54000000|uint32(n), rAArch64CondBr19)})
		}
	}

	for i, name := range []string{"smax", "umax", "smin", "umin"} {
		low, high := int64(0), int64(255)
		if name[0] == 's' {
			low, high = -128, 127
		}
		rows = append(rows, asmRow{name, "r,r,r", three(op3(0x9AC06000 | uint32(i)<<10))},
			asmRow{name, "r,r,#", func(a asmArgs) uint32 {
				n := a.ops[2].imm
				if n < low || n > high {
					return encFail("immediate %d", n)
				}
				return a.pick(1<<31, 0) | 0x11C00000 | uint32(i)<<18 | uint32(n)&0xFF<<10 | reg(a.r(1))<<5 | reg(a.r(0))
			}})
	}
	for name, word := range map[string]uint32{"abs": 0xDAC02000, "cnt": 0xDAC01C00, "ctz": 0xDAC01800} {
		rows = append(rows, asmRow{name, "r,r", func(a asmArgs) uint32 { return word&^a.pick(0, 1<<31) | reg(a.r(1))<<5 | reg(a.r(0)) }})
	}

	// Loads and stores of each size: with an offset that is not scaled, without
	// privileges, in order (RCpc), exclusive, and with acquire or release.
	for _, m := range []struct {
		name string
		form string
		word uint32 // size and opc, in the bits of ldur
	}{
		{"str%sb", "w", 0x38000000}, {"ldr%sb", "w", 0x38400000}, {"ldr%ssb", "x", 0x38800000}, {"ldr%ssb", "w", 0x38C00000},
		{"str%sh", "w", 0x78000000}, {"ldr%sh", "w", 0x78400000}, {"ldr%ssh", "x", 0x78800000}, {"ldr%ssh", "w", 0x78C00000},
		{"str%s", "w", 0xB8000000}, {"ldr%s", "w", 0xB8400000}, {"ldr%ssw", "x", 0xB8800000}, {"str%s", "x", 0xF8000000}, {"ldr%s", "x", 0xF8400000},
	} {
		op, rest := m.name[:2], m.name[5:]
		rows = append(rows,
			asmRow{op + "ur" + rest, m.form + ",mem", memOffset(m.word)},
			asmRow{op + "tr" + rest, m.form + ",mem", memOffset(m.word | 0x800)})
		name := op + "lur"
		if op == "ld" {
			name = "ldapur"
		}
		rows = append(rows, asmRow{name + rest, m.form + ",mem", memOffset(m.word&0xC0C00000 | 0x19000000)})
	}
	for _, size := range []struct {
		suffix string
		word   uint32
	}{{"b", 0}, {"h", 0x40000000}} {
		w := size.word
		rows = append(rows,
			asmRow{"ldxr" + size.suffix, "w,mem", memPlain(0x08407C00 | w)}, asmRow{"ldaxr" + size.suffix, "w,mem", memPlain(0x0840FC00 | w)},
			asmRow{"stxr" + size.suffix, "w,w,mem", memPlain(0x08007C00 | w)}, asmRow{"stlxr" + size.suffix, "w,w,mem", memPlain(0x0800FC00 | w)},
			asmRow{"ldar" + size.suffix, "w,mem", memPlain(0x08C0FC00 | w)}, asmRow{"stlr" + size.suffix, "w,mem", memPlain(0x0880FC00 | w)},
			asmRow{"ldlar" + size.suffix, "w,mem", memPlain(0x08C07C00 | w)}, asmRow{"stllr" + size.suffix, "w,mem", memPlain(0x08807C00 | w)},
			asmRow{"ldapr" + size.suffix, "w,mem", memPlain(0x38BFC000 | w)})
	}
	rows = append(rows, asmRow{"ldlar", "r,mem", memPlain(0x88C07C00)}, asmRow{"stllr", "r,mem", memPlain(0x88807C00)}, asmRow{"ldapr", "r,mem", memPlain(0xB8BFC000)})

	// Atomic operations (LSE).
	for _, order := range []struct {
		suffix string
		cas    uint32
		op     uint32
	}{{"", 0, 0}, {"a", 1 << 22, 1 << 23}, {"l", 1 << 15, 1 << 22}, {"al", 1<<22 | 1<<15, 3 << 22}} {
		rows = append(rows, asmRow{"casp" + order.suffix, "r,r,r,r,mem", casPair(0x08207C00 | order.cas)})
		for _, size := range []struct {
			suffix, form string
			word         uint32
		}{{"b", "w,w", 0}, {"h", "w,w", 1 << 30}, {"", "r,r", 2 << 30}} {
			rows = append(rows, asmRow{"cas" + order.suffix + size.suffix, size.form + ",mem", atomic(0x08A07C00 | order.cas | size.word)},
				asmRow{"swp" + order.suffix + size.suffix, size.form + ",mem", atomic(0x38208000 | order.op | size.word)})
			for i, op := range []string{"add", "clr", "eor", "set", "smax", "smin", "umax", "umin"} {
				word := 0x38200000 | order.op | size.word | uint32(i)<<12
				rows = append(rows, asmRow{"ld" + op + order.suffix + size.suffix, size.form + ",mem", atomic(word)})
				if order.op&(1<<23) == 0 { // the store: the old value is not wanted
					form, _, _ := strings.Cut(size.form, ",")
					rows = append(rows, asmRow{"st" + op + order.suffix + size.suffix, form + ",mem", func(a asmArgs) uint32 {
						return a.pick(word|1<<30, word) | reg(a.r(0))<<16 | a.base(1) | regXZR
					}})
				}
			}
		}
	}
	return rows
}

func prefetchLiteral(a asmArgs) uint32 {
	a.target(1, rAArch64LdPrelLo19)
	return 0xD8000000 | a.dataReg(0)
}

func prefetchMem(a asmArgs) uint32 {
	op := a.dataReg(0)
	a.ops = append([]asmOpnd{{kind: opndReg}}, a.ops[1:]...)
	if a.ops[1].pre || a.ops[1].index != nil && op >= 24 { // that is rprfm
		return encFail("address")
	}
	return memAccess(0xF9800000, 3)(a) | op
}

// narrow32 is Xd, Wn: the extension that writing Wd makes.
func narrow32(n int) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 { return bitfield(opUBFM, asmArgs{a.ops, false, a.fix}, 0, n-1) }
}

// inverted is Rd, Rn, #n of bic: and, with the other bits.
func inverted(op uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		ops := append([]asmOpnd(nil), a.ops...)
		if ops[2].imm = ^ops[2].imm; !a.wide {
			if n := a.ops[2].imm; n < -1<<31 || n >= 1<<32 {
				return encFail("%d is not a logical immediate", n)
			}
			ops[2].imm &= 1<<32 - 1
		}
		return logicalImm(op)(asmArgs{ops, a.wide, a.fix})
	}
}

// noTemporal is a pair with an offset only.
func noTemporal(enc func(asmArgs) uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		if a.ops[2].pre {
			return encFail("address")
		}
		return enc(a)
	}
}

func onlyName(name string, word uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		if a.ops[0].name != name {
			return encFail("'%s' is expected", name)
		}
		return word
	}
}

func loadAuthenticated(op uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		m := a.ops[1]
		if m.index != nil || m.expr != nil || m.reg == regXZR && !m.sp {
			return encFail("address")
		}
		n := sfield("offset", int(m.imm), 8, 10)
		word := op | n>>9<<22 | n&0x1FF<<12 | reg(m.reg)<<5 | reg(a.r(0))
		if m.pre {
			word |= 1 << 11
		}
		return word
	}
}

func tagAdd(op uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		if a.n(2)%16 != 0 {
			return encFail("offset %d is not a multiple of 16", a.n(2))
		}
		return op | ufield("offset", a.n(2)/16, 6)<<16 | a.field(3, 4, 10) | reg(a.r(1))<<5 | reg(a.r(0))
	}
}
