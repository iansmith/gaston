package main

import (
	"math/bits"
	"strings"
)

// asmtable.go — the instructions of assembler text that gaston knows. A row
// gives a mnemonic one form of operands and the encoder for it. To add an
// instruction, add its rows here and a line for each to asmEncodings in
// asmtable_test.go, which compares the encoding with the host's assembler.
//
// The operand forms, separated by commas; one with "?" may be left out:
//
//	r      a general register or the zero register, of the instruction's width:
//	       all operands r and s of an instruction have the same
//	s      the same, or the stack pointer instead of the zero register
//	x w    a 64-bit, a 32-bit register or zero register
//	#      an integer; whether it fits is up to the encoder
//	shift  lsl, lsr, asr or ror, and by how much
//	ext    an extension: uxtw, sxtw #2, lsl #3
//	mem    an address in brackets
//	cond   a condition
//	name   another word: the option of a barrier, a system register
type asmRow struct {
	name string
	form string
	enc  func(a asmArgs) uint32
}

// asmArgs are the operands of an instruction that has the form of a row.
type asmArgs struct {
	ops  []asmOpnd
	wide bool // the operands r and s have 64 bits
}

func (a asmArgs) r(i int) int { return a.ops[i].reg }

// n is the integer operand i.
func (a asmArgs) n(i int) int { return int(a.ops[i].imm) }

// opt returns operand i, nil if it is left out.
func (a asmArgs) opt(i int) *asmOpnd {
	if i < len(a.ops) {
		return &a.ops[i]
	}
	return nil
}

func (a asmArgs) width() int {
	if a.wide {
		return 64
	}
	return 32
}

// sized makes of the encoding of a 64-bit instruction the one for the width of
// the operands, where bit 31 is all the difference.
func (a asmArgs) sized(word uint32) uint32 {
	if a.wide {
		return word
	}
	return word &^ (1 << 31)
}

// pick returns the 64-bit or the 32-bit encoding.
func (a asmArgs) pick(wide, narrow uint32) uint32 {
	if a.wide {
		return wide
	}
	return narrow
}

// ── encoders of the common shapes ───────────────────────────────────────────

// fixed is an instruction without operands.
func fixed(word uint32) func(asmArgs) uint32 {
	return func(asmArgs) uint32 { return word }
}

// two, three and four are instructions on registers: Rd, Rn, Rm, Ra.
func two(enc func(rd, rn int) uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 { return a.sized(enc(a.r(0), a.r(1))) }
}

func three(enc func(rd, rn, rm int) uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 { return a.sized(enc(a.r(0), a.r(1), a.r(2))) }
}

func four(enc func(rd, rn, rm, ra int) uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 { return a.sized(enc(a.r(0), a.r(1), a.r(2), a.r(3))) }
}

// op3 is the encoder of Rd, Rn, Rm with the given opcode.
func op3(op uint32) func(rd, rn, rm int) uint32 {
	return func(rd, rn, rm int) uint32 { return op | reg(rm)<<16 | reg(rn)<<5 | reg(rd) }
}

// op4 is the encoder of Rd, Rn, Rm, Ra with the given opcode.
func op4(op uint32) func(rd, rn, rm, ra int) uint32 {
	return func(rd, rn, rm, ra int) uint32 { return op3(op)(rd, rn, rm) | reg(ra)<<10 }
}

// long is the operands Xd, Wn, Wm, Xa of a multiplication that widens.
func long(op uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 { return op4(op)(a.r(0), a.r(1), a.r(2), a.r(3)) }
}

// longMul is the same without Xa, which is the zero register.
func longMul(op uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 { return op4(op)(a.r(0), a.r(1), a.r(2), regXZR) }
}

// at gives the operands of the instruction their places in another one that it
// is an alias of: -1 is the zero register.
func at(enc func(asmArgs) uint32, places ...int) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		zero := asmOpnd{kind: opndReg, reg: regXZR, wide: a.wide}
		var ops []asmOpnd
		for _, p := range places {
			switch {
			case p < 0:
				ops = append(ops, zero)
			case p < len(a.ops):
				ops = append(ops, a.ops[p])
			}
		}
		return enc(asmArgs{ops, a.wide})
	}
}

// shiftKind is the field of a shift; logical instructions have ror as well.
func shiftKind(s *asmOpnd, ror bool) uint32 {
	kind := strings.Index("lsl lsr asr ror", s.name) / 4
	if kind == 3 && !ror {
		return encFail("shift '%s'", s.name)
	}
	return uint32(kind)
}

// shifted is Rd, Rn, Rm{, shift #n}.
func shifted(enc func(rd, rn, rm int) uint32, ror bool) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		word := three(enc)(a)
		if s := a.opt(3); s != nil {
			word |= shiftKind(s, ror)<<22 | shiftBy(a, s.imm)<<10
		}
		return word
	}
}

// shiftBy is the 6-bit field of a shift by less than the width.
func shiftBy(a asmArgs, n int64) uint32 {
	if n < 0 || n >= int64(a.width()) {
		return encFail("shift by %d in a %d-bit register", n, a.width())
	}
	return uint32(n)
}

// extended is Rd, Rn, Rm{, extend #n}: add and subtract with the stack pointer
// or an extended register.
func extended(op uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		ext := a.opt(3)
		option, amount := map[bool]int{true: 3, false: 2}[a.wide], int64(0)
		if ext != nil {
			if ext.name != "lsl" {
				option = extendOption(ext.name)
			}
			amount = ext.imm
		}
		m := a.ops[2]
		if m.wide != (a.wide && option&3 == 3) {
			return encFail("the extension of a register of the other width")
		}
		if amount < 0 || amount > 4 {
			return encFail("shift by %d after an extension", amount)
		}
		return a.sized(op3(op)(a.r(0), a.r(1), a.r(2)) | uint32(option)<<13 | uint32(amount)<<10)
	}
}

func extendOption(name string) int {
	i := strings.Index("uxtb uxth uxtw uxtx sxtb sxth sxtw sxtx", name)
	if i < 0 {
		encFail("extension '%s'", name)
	}
	return i / 5
}

// addImm is Rd, Rn, #n{, lsl #12}: op adds or subtracts, and the assembler
// takes the other one for a negative number.
func addImm(op uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		n, high, op := a.ops[2].imm, false, op
		if n < 0 {
			n, op = -n, op^1<<30
		}
		s := a.opt(3)
		switch {
		case s != nil && (s.name != "lsl" || s.imm != 0 && s.imm != 12):
			return encFail("the shift of an immediate is lsl #0 or lsl #12")
		case s != nil:
			high = s.imm == 12
		case n >= 1<<12 && n&0xFFF == 0:
			n, high = n>>12, true
		}
		if n < 0 || n >= 1<<12 {
			return encFail("immediate %d", a.ops[2].imm)
		}
		word := op | uint32(n)<<10 | reg(a.r(1))<<5 | reg(a.r(0))
		if high {
			word |= 1 << 22
		}
		return a.sized(word)
	}
}

// bitmask returns the N:immr:imms field of a logical immediate.
func bitmask(n int64, width int) (uint32, bool) {
	v := uint64(n)
	if width == 32 {
		if n < -1<<31 || n >= 1<<32 {
			return 0, false
		}
		v = v&0xFFFFFFFF | v<<32
	}
	if v == 0 || v == ^uint64(0) {
		return 0, false
	}
	// The value repeats an element of size bits: ones ones, rotated right by rot.
	size := 64
	for size > 2 {
		half := size / 2
		if mask := uint64(1)<<half - 1; v&mask != v>>half&mask {
			break
		}
		size = half
	}
	mask := ^uint64(0) >> (64 - size)
	elem := v & mask
	ones := bits.OnesCount64(elem)
	for rot := 0; rot < size; rot++ {
		rotated := (elem<<rot | elem>>(size-rot)) & mask
		if rotated == uint64(1)<<ones-1 {
			imms := uint32(0x3F&^(2*size-1)) | uint32(ones-1)
			field := uint32(rot)<<6 | imms
			if size == 64 {
				field = 1<<12 | uint32(rot)<<6 | uint32(ones-1)
			}
			return field, true
		}
	}
	return 0, false
}

// logicalImm is Rd, Rn, #n.
func logicalImm(op uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		field, ok := bitmask(a.ops[2].imm, a.width())
		if !ok {
			return encFail("%d is not a logical immediate", a.ops[2].imm)
		}
		return a.sized(op | field<<10 | reg(a.r(1))<<5 | reg(a.r(0)))
	}
}

// movImm is Rd, #n: MOVZ, MOVN or ORR, whichever makes the number in one
// instruction.
func movImm(a asmArgs) uint32 {
	n := a.ops[1].imm
	v := uint64(n)
	if !a.wide {
		if n < -1<<31 || n >= 1<<32 {
			return encFail("immediate %d", n)
		}
		v &= 0xFFFFFFFF
	}
	mask := ^uint64(0) >> (64 - a.width())
	for shift := 0; shift < a.width(); shift += 16 {
		if v&^(0xFFFF<<shift) == 0 {
			return a.sized(encMOVZ(a.r(0), int(v>>shift), shift))
		}
	}
	for shift := 0; shift < a.width(); shift += 16 {
		if not := ^v & mask; not&^(0xFFFF<<shift) == 0 {
			return a.sized(encMOVN(a.r(0), int(not>>shift), shift))
		}
	}
	if field, ok := bitmask(n, a.width()); ok {
		return a.sized(0xB2000000 | field<<10 | regXZR<<5 | reg(a.r(0)))
	}
	return encFail("%d does not fit in one instruction", n)
}

// movWide is Rd, #n{, lsl #shift}.
func movWide(enc func(rd, imm16, shift int) uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		shift := 0
		if s := a.opt(2); s != nil {
			if shift = int(s.imm); s.name != "lsl" || shift < 0 || shift%16 != 0 || shift >= a.width() {
				return encFail("shift by %d", shift)
			}
		}
		return a.sized(enc(a.r(0), a.n(1), shift))
	}
}

// bitfield is the encoding of SBFM, BFM or UBFM on operands 0 and 1.
func bitfield(op uint32, a asmArgs, immr, imms int) uint32 {
	word := op | shiftBy(a, int64(immr))<<16 | shiftBy(a, int64(imms))<<10 | reg(a.r(1))<<5 | reg(a.r(0))
	if a.wide {
		word |= 1<<31 | 1<<22
	}
	return word
}

const (
	opSBFM = 0x13000000
	opBFM  = 0x33000000
	opUBFM = 0x53000000
)

// shiftImm is Rd, Rn, #n of the instruction lsl, lsr or asr.
func shiftImm(name string) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		n, w := int(shiftBy(a, a.ops[2].imm)), a.width()
		switch name {
		case "lsl":
			return bitfield(opUBFM, a, (w-n)%w, w-1-n)
		case "lsr":
			return bitfield(opUBFM, a, n, w-1)
		}
		return bitfield(opSBFM, a, n, w-1)
	}
}

// extract is Rd, Rn, #lsb, #width of ubfx, sbfx and bfxil; insert that of bfi.
func extract(op uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		checkField(a)
		return bitfield(op, a, a.n(2), a.n(2)+a.n(3)-1)
	}
}

func insert(op uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		checkField(a)
		return bitfield(op, a, (a.width()-a.n(2))%a.width(), a.n(3)-1)
	}
}

func checkField(a asmArgs) {
	if lsb, n := a.ops[2].imm, a.ops[3].imm; lsb < 0 || n < 1 || lsb >= 64 || n > 64 || lsb+n > int64(a.width()) {
		encFail("a field of %d bits at bit %d of %d", n, lsb, a.width())
	}
}

// narrow is Rd, Wn: the sign or zero extension of the low bits.
func narrow(op uint32, n int) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 { return bitfield(op, asmArgs{a.ops, a.ops[0].wide}, 0, n-1) }
}

// extr is Rd, Rn, Rm, #lsb.
func extr(a asmArgs) uint32 {
	word := op3(0x13800000)(a.r(0), a.r(1), a.r(2)) | shiftBy(a, a.ops[3].imm)<<10
	if a.wide {
		word |= 1<<31 | 1<<22
	}
	return word
}

var asmConds = map[string]int{
	"eq": condEQ, "ne": condNE, "cs": condHS, "hs": condHS, "cc": condLO, "lo": condLO,
	"mi": condMI, "pl": condMI ^ 1, "vs": condVS, "vc": condVC, "hi": condHI, "ls": condLS,
	"ge": condGE, "lt": condLT, "gt": condGT, "le": condLE, "al": 14, "nv": 15,
}

// condSel is Rd, Rn, Rm, cond.
func condSel(op uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		return a.sized(op3(op)(a.r(0), a.r(1), a.r(2)) | cond4(asmConds[a.ops[3].name])<<12)
	}
}

// condSet is Rd, cond (cset, csetm), and Rd, Rn, cond (cinc): aliases with the
// opposite condition.
func condSet(op uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		rn, last := regXZR, len(a.ops)-1
		if last == 2 {
			rn = a.r(1)
		}
		cond := asmConds[a.ops[last].name]
		if cond >= 14 {
			return encFail("condition '%s'", a.ops[last].name)
		}
		return a.sized(op3(op)(a.r(0), rn, rn) | cond4(cond^1)<<12)
	}
}

// barrier is an option of dmb and dsb, by name or number.
func barrier(op uint32) func(asmArgs) uint32 {
	options := map[string]int{
		"oshld": 1, "oshst": 2, "osh": 3, "nshld": 5, "nshst": 6, "nsh": 7,
		"ishld": 9, "ishst": 10, "ish": 11, "ld": 13, "st": 14, "sy": 15,
	}
	return func(a asmArgs) uint32 {
		n := 15 // isb without an option
		if o := a.opt(0); o != nil && o.kind == opndImm {
			n = int(o.imm)
		} else if o != nil {
			var ok bool
			if n, ok = options[o.name]; !ok || op == opISB && n != 15 {
				return encFail("barrier option '%s'", o.name)
			}
		}
		return op | ufield("barrier option", n, 4)<<8
	}
}

const (
	opDSB = 0xD503309F
	opDMB = 0xD50330BF
	opISB = 0xD50330DF
)

// asmSysRegs are the system registers that a program can read.
var asmSysRegs = map[string]int{
	"cntvct_el0": 0x1F02 << 5, "cntfrq_el0": 0x1F00 << 5,
	"tpidr_el0": 0x1E82 << 5, "tpidrro_el0": 0x1E83 << 5,
	"ctr_el0": 0x1801 << 5, "dczid_el0": 0x1807 << 5,
	"fpcr": sysFPCR, "fpsr": sysFPSR, "nzcv": 0x1A10 << 5,
}

func readSysReg(a asmArgs) uint32 {
	sysreg, ok := asmSysRegs[a.ops[1].name]
	if !ok {
		return encFail("system register '%s'", a.ops[1].name)
	}
	return encMRS(a.r(0), sysreg)
}

// memAccess is Rt, [address]{, #n}: op is the load or store with an unsigned
// offset, of 1<<scale bytes.
func memAccess(op uint32, scale int) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		m := a.ops[1]
		word := op | reg(m.reg)<<5 | reg(a.r(0))
		unscaled := func(n int64) uint32 { return word&^(1<<24) | sfield("offset", int(n), 1, 9)<<12 }
		if m.reg == regXZR && !m.sp {
			return encFail("the zero register is not an address")
		}
		if post := a.opt(2); post != nil {
			if m.hasImm || m.index != nil || m.pre {
				return encFail("two offsets")
			}
			return unscaled(post.imm) | 1<<10
		}
		switch {
		case m.index != nil:
			return memIndex(word&^(1<<24), scale, m)
		case m.pre:
			return unscaled(m.imm) | 3<<10
		case m.imm >= 0 && m.imm%(1<<scale) == 0 && m.imm>>scale < 1<<12:
			return word | uint32(m.imm>>scale)<<10
		}
		return unscaled(m.imm)
	}
}

func memIndex(word uint32, scale int, m asmOpnd) uint32 {
	option, amount, written := 3, int64(0), false
	if m.ext != nil {
		if m.ext.name != "lsl" {
			option = extendOption(m.ext.name)
		}
		amount, written = m.ext.imm, m.ext.hasImm
		if m.ext.name == "lsl" && !written {
			return encFail("a shift without an amount")
		}
	}
	switch {
	case m.pre || m.index.sp:
		return encFail("index")
	case option&2 == 0 || m.index.wide != (option&1 == 1):
		return encFail("the extension of the index")
	case amount != 0 && amount != int64(scale):
		return encFail("shift by %d of the index of a %d-byte access", amount, 1<<scale)
	}
	word |= 1<<21 | reg(m.index.reg)<<16 | uint32(option)<<13 | 2<<10
	if amount != 0 || scale == 0 && written {
		word |= 1 << 12
	}
	return word
}

// memPair is Rt, Rt2, [address]{, #n}: op is the form with an offset.
func memPair(op uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		m, off := a.ops[2], a.ops[2].imm
		word := a.pick(op|1<<31, op) | reg(a.r(1))<<10 | reg(m.reg)<<5 | reg(a.r(0))
		post := a.opt(3)
		switch {
		case m.index != nil || m.reg == regXZR && !m.sp || post != nil && (m.hasImm || m.pre):
			return encFail("address")
		case post != nil:
			word, off = word&^(1<<24)|1<<23, post.imm
		case m.pre:
			word |= 1 << 23
		}
		return word | sfield("offset", int(off), a.width()/8, 7)<<15
	}
}

// memPlain is an access to [base] alone, with the register of the status first
// where the instruction has one.
func memPlain(op uint32) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		last := len(a.ops) - 1
		m, t := a.ops[last], a.ops[last-1]
		if m.imm != 0 || m.index != nil || m.pre || m.reg == regXZR && !m.sp {
			return encFail("address")
		}
		word := op | reg(m.reg)<<5 | reg(t.reg)
		if t.wide {
			word |= 1 << 30
		}
		if last == 2 {
			word |= reg(a.r(0)) << 16
		} else {
			word |= 31 << 16
		}
		return word
	}
}

// ── the table ───────────────────────────────────────────────────────────────

var asmTable = func() map[string][]asmRow {
	rows := []asmRow{
		{"nop", "", fixed(encNOP())},
		{"yield", "", fixed(0xD503203F)},
		{"wfe", "", fixed(0xD503205F)},
		{"wfi", "", fixed(0xD503207F)},
		{"sev", "", fixed(0xD503209F)},
		{"sevl", "", fixed(0xD50320BF)},
		{"dmb", "name", barrier(opDMB)},
		{"dmb", "#", barrier(opDMB)},
		{"dsb", "name", barrier(opDSB)},
		{"dsb", "#", barrier(opDSB)},
		{"isb", "name?", barrier(opISB)},
		{"isb", "#", barrier(opISB)},
		{"mrs", "x,name", readSysReg},

		{"mov", "r,r", at(three(encORR), 0, -1, 1)},
		{"mov", "s,s", func(a asmArgs) uint32 { return a.sized(encADDimm(a.r(0), a.r(1), 0)) }},
		{"mov", "r,#", movImm},
		{"movz", "r,#,shift?", movWide(encMOVZ)},
		{"movn", "r,#,shift?", movWide(encMOVN)},
		{"movk", "r,#,shift?", movWide(encMOVK)},

		{"adc", "r,r,r", three(encADC)},
		{"adcs", "r,r,r", three(op3(0xBA000000))},
		{"sbc", "r,r,r", three(encSBC)},
		{"sbcs", "r,r,r", three(encSBCS)},
		{"ngc", "r,r", two(encNGC)},
		{"ngcs", "r,r", at(three(encSBCS), 0, -1, 1)},
		{"neg", "r,r,shift?", at(shifted(encSUBreg, false), 0, -1, 1, 2)},
		{"negs", "r,r,shift?", at(shifted(encSUBS, false), 0, -1, 1, 2)},

		{"mvn", "r,r,shift?", at(shifted(op3(0xAA200000), true), 0, -1, 1, 2)},
		{"tst", "r,r,shift?", at(shifted(op3(0xEA000000), true), -1, 0, 1, 2)},
		{"tst", "r,#", at(logicalImm(0xF2000000), -1, 0, 1)},

		{"lsl", "r,r,r", three(encLSLV)},
		{"lsr", "r,r,r", three(encLSRV)},
		{"asr", "r,r,r", three(encASRV)},
		{"ror", "r,r,r", three(op3(0x9AC02C00))},
		{"lsl", "r,r,#", shiftImm("lsl")},
		{"lsr", "r,r,#", shiftImm("lsr")},
		{"asr", "r,r,#", shiftImm("asr")},
		{"ror", "r,r,#", at(extr, 0, 1, 1, 2)},
		{"extr", "r,r,r,#", extr},
		{"ubfx", "r,r,#,#", extract(opUBFM)},
		{"sbfx", "r,r,#,#", extract(opSBFM)},
		{"bfxil", "r,r,#,#", extract(opBFM)},
		{"bfi", "r,r,#,#", insert(opBFM)},
		{"ubfiz", "r,r,#,#", insert(opUBFM)},
		{"sbfiz", "r,r,#,#", insert(opSBFM)},
		{"uxtb", "w,w", narrow(opUBFM, 8)},
		{"uxth", "w,w", narrow(opUBFM, 16)},
		{"sxtb", "r,w", narrow(opSBFM, 8)},
		{"sxth", "r,w", narrow(opSBFM, 16)},
		{"sxtw", "x,w", narrow(opSBFM, 32)},

		{"mul", "r,r,r", three(encMUL)},
		{"mneg", "r,r,r", at(four(op4(0x9B008000)), 0, 1, 2, -1)},
		{"madd", "r,r,r,r", four(encMADD)},
		{"msub", "r,r,r,r", four(encMSUB)},
		{"umull", "x,w,w", longMul(0x9BA00000)},
		{"smull", "x,w,w", longMul(0x9B200000)},
		{"umnegl", "x,w,w", longMul(0x9BA08000)},
		{"smnegl", "x,w,w", longMul(0x9B208000)},
		{"umaddl", "x,w,w,x", long(0x9BA00000)},
		{"smaddl", "x,w,w,x", long(0x9B200000)},
		{"umsubl", "x,w,w,x", long(0x9BA08000)},
		{"smsubl", "x,w,w,x", long(0x9B208000)},
		{"umulh", "x,x,x", func(a asmArgs) uint32 { return encUMULH(a.r(0), a.r(1), a.r(2)) }},
		{"smulh", "x,x,x", func(a asmArgs) uint32 { return encSMULH(a.r(0), a.r(1), a.r(2)) }},
		{"udiv", "r,r,r", three(encUDIV)},
		{"sdiv", "r,r,r", three(encSDIV)},

		{"rbit", "r,r", two(encRBIT)},
		{"clz", "r,r", two(encCLZ)},
		{"cls", "r,r", two(func(rd, rn int) uint32 { return encCLZ(rd, rn) | 1<<10 })},
		{"rev", "x,x", func(a asmArgs) uint32 { return encREV64(a.r(0), a.r(1)) }},
		{"rev", "w,w", func(a asmArgs) uint32 { return encREV32(a.r(0), a.r(1)) &^ (1 << 31) }},
		{"rev16", "r,r", two(func(rd, rn int) uint32 { return 0xDAC00400 | reg(rn)<<5 | reg(rd) })},
		{"rev32", "x,x", func(a asmArgs) uint32 { return 0xDAC00800 | reg(a.r(1))<<5 | reg(a.r(0)) }},

		{"csel", "r,r,r,cond", condSel(0x9A800000)},
		{"csinc", "r,r,r,cond", condSel(0x9A800400)},
		{"csinv", "r,r,r,cond", condSel(0xDA800000)},
		{"csneg", "r,r,r,cond", condSel(0xDA800400)},
		{"cset", "r,cond", condSet(0x9A800400)},
		{"csetm", "r,cond", condSet(0xDA800000)},
		{"cinc", "r,r,cond", condSet(0x9A800400)},
		{"cinv", "r,r,cond", condSet(0xDA800000)},
		{"cneg", "r,r,cond", condSet(0xDA800400)},

		{"ldr", "x,mem,#?", memAccess(0xF9400000, 3)},
		{"ldr", "w,mem,#?", memAccess(0xB9400000, 2)},
		{"ldrb", "w,mem,#?", memAccess(0x39400000, 0)},
		{"ldrh", "w,mem,#?", memAccess(0x79400000, 1)},
		{"ldrsb", "x,mem,#?", memAccess(0x39800000, 0)},
		{"ldrsb", "w,mem,#?", memAccess(0x39C00000, 0)},
		{"ldrsh", "x,mem,#?", memAccess(0x79800000, 1)},
		{"ldrsh", "w,mem,#?", memAccess(0x79C00000, 1)},
		{"ldrsw", "x,mem,#?", memAccess(0xB9800000, 2)},
		{"str", "x,mem,#?", memAccess(0xF9000000, 3)},
		{"str", "w,mem,#?", memAccess(0xB9000000, 2)},
		{"strb", "w,mem,#?", memAccess(0x39000000, 0)},
		{"strh", "w,mem,#?", memAccess(0x79000000, 1)},
		{"ldp", "r,r,mem,#?", memPair(0x29400000)},
		{"stp", "r,r,mem,#?", memPair(0x29000000)},

		{"ldar", "r,mem", memPlain(0x88C0FC00)},
		{"stlr", "r,mem", memPlain(0x8880FC00)},
		{"ldxr", "r,mem", memPlain(0x88407C00)},
		{"ldaxr", "r,mem", memPlain(0x8840FC00)},
		{"stxr", "w,r,mem", memPlain(0x88007C00)},
		{"stlxr", "w,r,mem", memPlain(0x8800FC00)},
		{"clrex", "", fixed(0xD5033F5F)},
	}
	// Add and subtract: on registers, with an immediate, and with an extended
	// register, which the stack pointer needs.
	for _, op := range []struct {
		name, compare string
		op            uint32 // Xd, Xn, Xm
	}{{"add", "", 0x8B000000}, {"adds", "cmn", 0xAB000000}, {"sub", "", 0xCB000000}, {"subs", "cmp", 0xEB000000}} {
		dest := "s"
		if op.compare != "" {
			dest = "r" // sets the flags: number 31 is the zero register
		}
		reg, imm, ext := shifted(op3(op.op), false), addImm(op.op^0x1A000000), extended(op.op|1<<21)
		rows = append(rows,
			asmRow{op.name, "r,r,r,shift?", reg},
			asmRow{op.name, dest + ",s,#,shift?", imm},
			asmRow{op.name, dest + ",s,r,ext?", ext},
			asmRow{op.name, dest + ",s,w,ext", ext})
		if op.compare != "" {
			rows = append(rows,
				asmRow{op.compare, "r,r,shift?", at(reg, -1, 0, 1, 2)},
				asmRow{op.compare, "s,#,shift?", at(imm, -1, 0, 1, 2)},
				asmRow{op.compare, "s,r,ext?", at(ext, -1, 0, 1, 2)},
				asmRow{op.compare, "s,w,ext", at(ext, -1, 0, 1, 2)})
		}
	}
	for _, op := range []struct {
		name string
		reg  uint32
		imm  uint32 // 0: there is no form with an immediate
	}{
		{"and", 0x8A000000, 0x92000000}, {"ands", 0xEA000000, 0xF2000000},
		{"orr", 0xAA000000, 0xB2000000}, {"eor", 0xCA000000, 0xD2000000},
		{"bic", 0x8A200000, 0}, {"bics", 0xEA200000, 0}, {"orn", 0xAA200000, 0}, {"eon", 0xCA200000, 0},
	} {
		rows = append(rows, asmRow{op.name, "r,r,r,shift?", shifted(op3(op.reg), true)})
		if op.imm != 0 {
			dest := "s"
			if op.name == "ands" {
				dest = "r"
			}
			rows = append(rows, asmRow{op.name, dest + ",r,#", logicalImm(op.imm)})
		}
	}
	table := make(map[string][]asmRow)
	for _, row := range rows {
		table[row.name] = append(table[row.name], row)
	}
	return table
}()

// match returns the operands for the encoder if ops have the form of the row.
func (row asmRow) match(ops []asmOpnd) (a asmArgs, ok bool) {
	var forms []string
	if row.form != "" {
		forms = strings.Split(row.form, ",")
	}
	if len(ops) > len(forms) {
		return a, false
	}
	a.ops = ops
	sized := false
	for i, form := range forms {
		form, optional := strings.CutSuffix(form, "?")
		if i >= len(ops) {
			if !optional {
				return a, false
			}
			continue
		}
		op := ops[i]
		switch form {
		case "r", "s":
			if op.kind != opndReg || sized && op.wide != a.wide || op.reg == 31 && op.sp != (form == "s") {
				return a, false
			}
			a.wide, sized = op.wide, true
		case "x", "w":
			ok = op.kind == opndReg && !op.sp && op.wide == (form == "x")
		case "#":
			ok = op.kind == opndImm
		case "shift":
			ok = op.kind == opndShift && op.hasImm && strings.Contains("lsl lsr asr ror", op.name)
		case "ext":
			ok = op.kind == opndShift && !strings.Contains("lsr asr ror", op.name) && (op.hasImm || op.name != "lsl")
		case "mem":
			ok = op.kind == opndMem
		case "cond":
			_, isCond := asmConds[op.name]
			ok = op.kind == opndName && isCond
		case "name":
			ok = op.kind == opndName
		default:
			panic("asmtable: operand form " + form)
		}
		if form != "r" && form != "s" && !ok {
			return a, false
		}
	}
	return a, true
}

// encodeAsm returns the machine word of an instruction.
func encodeAsm(inst asmInst) (uint32, *asmError) {
	rows := asmTable[inst.name]
	if rows == nil {
		return 0, asmErrorf(inst.pos, "unknown instruction '%s'", inst.name)
	}
	reason := "these operands are not supported"
	for _, row := range rows {
		a, ok := row.match(inst.ops)
		if !ok {
			continue
		}
		word, err := row.encode(a)
		if err == nil {
			return word, nil
		}
		reason = err.Error()
	}
	return 0, asmErrorf(inst.pos, "'%s': %s", inst.name, reason)
}

// encode runs the encoder, whose panic says that an operand does not fit.
func (row asmRow) encode(a asmArgs) (word uint32, err error) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(encError)
			if !ok {
				panic(r)
			}
			err = e
		}
	}()
	return row.enc(a), nil
}
