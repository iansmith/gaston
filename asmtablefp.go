package main

import "math"

// asmtablefp.go — the scalar instructions on SIMD&FP registers, and the loads and
// stores of them.

// fpImm8 returns the 8 bits of a number that fmov takes: a sign, 1.0 to 1.9375 in
// sixteenths, and an exponent from -3 to 4.
func fpImm8(op asmOpnd) uint32 {
	f := op.fp
	if op.kind == opndImm {
		f = float64(op.imm)
	}
	b := math.Float64bits(f)
	exp := int(b>>52&0x7FF) - 1023
	if b&(1<<48-1) != 0 || exp < -3 || exp > 4 {
		return encFail("invalid floating-point constant")
	}
	return uint32(b>>63)<<7 | uint32((exp+3)&7^4)<<4 | uint32(b>>48&0xF)
}

var fpTypes = []struct {
	form string
	word uint32 // the field ptype
}{{"S", 0}, {"D", 1 << 22}, {"H", 3 << 22}}

func asmRowsFP() []asmRow {
	exact := func(name, form string, word uint32) asmRow { return asmRow{name, form, regs(word)} }
	rows := []asmRow{
		exact("fmov", "w,S", 0x1E260000), exact("fmov", "S,w", 0x1E270000), exact("fmov", "x,D", 0x9E660000), exact("fmov", "D,x", 0x9E670000),
		exact("fmov", "w,H", 0x1EE60000), exact("fmov", "H,w", 0x1EE70000), exact("fmov", "x,H", 0x9EE60000), exact("fmov", "H,x", 0x9EE70000),
		{"fmov", "x,d[]", highHalf(0x9EAE0000, 1)}, {"fmov", "d[],x", highHalf(0x9EAF0000, 0)},
		exact("fcvt", "D,S", 0x1E22C000), exact("fcvt", "H,S", 0x1E23C000), exact("fcvt", "S,D", 0x1E624000), exact("fcvt", "H,D", 0x1E63C000),
		exact("fcvt", "S,H", 0x1EE24000), exact("fcvt", "D,H", 0x1EE2C000), exact("bfcvt", "H,S", 0x1E634000),
		exact("fjcvtzs", "w,D", 0x1E7E0000),
	}
	for _, t := range fpTypes {
		f, w := t.form, t.word
		for name, op := range map[string]uint32{
			"fmov": 0x1E204000, "fabs": 0x1E20C000, "fneg": 0x1E214000, "fsqrt": 0x1E21C000,
			"frintn": 0x1E244000, "frintp": 0x1E24C000, "frintm": 0x1E254000, "frintz": 0x1E25C000, "frinta": 0x1E264000, "frintx": 0x1E274000, "frinti": 0x1E27C000,
			"frint32z": 0x1E284000, "frint32x": 0x1E28C000, "frint64z": 0x1E294000, "frint64x": 0x1E29C000,
		} {
			if f != "H" || op < 0x1E280000 {
				rows = append(rows, exact(name, f+","+f, op|w))
			}
		}
		for i, name := range []string{"fmul", "fdiv", "fadd", "fsub", "fmax", "fmin", "fmaxnm", "fminnm", "fnmul"} {
			rows = append(rows, exact(name, f+","+f+","+f, 0x1E200800|w|uint32(i)<<12))
		}
		for i, name := range []string{"fmadd", "fmsub", "fnmadd", "fnmsub"} {
			rows = append(rows, exact(name, f+","+f+","+f+","+f, 0x1F000000|w|uint32(i&1)<<15|uint32(i>>1)<<21))
		}
		for i, name := range []string{"fcmp", "fcmpe"} {
			op := 0x1E202000 | w | uint32(i)<<4
			rows = append(rows,
				asmRow{name, f + "," + f, func(a asmArgs) uint32 { return op | reg(a.r(0))<<5 | reg(a.r(1))<<16 }},
				asmRow{name, f + ",f#", func(a asmArgs) uint32 { zeroOperand(a.ops[1]); return op | 8 | reg(a.r(0))<<5 }})
		}
		for i, name := range []string{"fccmp", "fccmpe"} {
			op := 0x1E200400 | w | uint32(i)<<4
			rows = append(rows, asmRow{name, f + "," + f + ",#,cond", func(a asmArgs) uint32 {
				return op | reg(a.r(0))<<5 | reg(a.r(1))<<16 | a.field(2, 4, 0) | cond4(asmConds[a.ops[3].name])<<12
			}})
		}
		rows = append(rows,
			asmRow{"fcsel", f + "," + f + "," + f + ",cond", func(a asmArgs) uint32 {
				return regs(0x1E200C00|w)(asmArgs{a.ops[:3], a.wide, a.fix}) | cond4(asmConds[a.ops[3].name])<<12
			}},
			asmRow{"fmov", f + ",f#", func(a asmArgs) uint32 { return 0x1E201000 | w | fpImm8(a.ops[1])<<13 | reg(a.r(0)) }})
		// Conversions with a general register: rounding mode and opcode.
		for name, op := range map[string]uint32{
			"fcvtns": 0x00, "fcvtnu": 0x01, "scvtf": 0x02, "ucvtf": 0x03, "fcvtas": 0x04, "fcvtau": 0x05,
			"fcvtps": 0x08, "fcvtpu": 0x09, "fcvtms": 0x10, "fcvtmu": 0x11, "fcvtzs": 0x18, "fcvtzu": 0x19,
		} {
			form, fixedPoint := "r,"+f, name == "fcvtzs" || name == "fcvtzu"
			if name[1:] == "cvtf" {
				form, fixedPoint = f+",r", true
			}
			word := 0x1E200000 | w | op<<16
			rows = append(rows, asmRow{name, form, func(a asmArgs) uint32 {
				return a.pick(word|1<<31, word) | reg(a.r(1))<<5 | reg(a.r(0))
			}})
			if fixedPoint {
				rows = append(rows, asmRow{name, form + ",#", func(a asmArgs) uint32 {
					n := a.n(2)
					if n < 1 || n > a.width() {
						return encFail("%d fractional bits", n)
					}
					return a.pick(word|1<<31, word)&^(1<<21) | uint32(64-n)<<10 | reg(a.r(1))<<5 | reg(a.r(0))
				}})
			}
		}
	}
	// Loads and stores.
	for scale, r := range []struct {
		form string
		word uint32
	}{{"B", 0x3D000000}, {"H", 0x7D000000}, {"S", 0xBD000000}, {"D", 0xFD000000}, {"Q", 0x3D800000}} {
		load := r.word | 1<<22
		rows = append(rows,
			asmRow{"str", r.form + ",mem,#?", memAccess(r.word, scale)}, asmRow{"ldr", r.form + ",mem,#?", memAccess(load, scale)},
			asmRow{"stur", r.form + ",mem", memOffset(r.word &^ (1 << 24))}, asmRow{"ldur", r.form + ",mem", memOffset(load &^ (1 << 24))})
		if scale < 2 {
			continue
		}
		pair := func(op uint32) func(asmArgs) uint32 {
			return func(a asmArgs) uint32 {
				return pairOffset(a, op|uint32(scale-2)<<30|reg(a.r(1))<<10|reg(a.ops[2].reg)<<5|reg(a.r(0)), 1<<scale)
			}
		}
		regs := r.form + "," + r.form + ",mem"
		rows = append(rows, asmRow{"stp", regs + ",#?", pair(0x2D000000)}, asmRow{"ldp", regs + ",#?", pair(0x2D400000)},
			asmRow{"stnp", regs, noTemporal(pair(0x2C000000))}, asmRow{"ldnp", regs, noTemporal(pair(0x2C400000))})
	}
	return rows
}

// highHalf is a move between a general register and the element 1 of v.d.
func highHalf(op uint32, vector int) func(asmArgs) uint32 {
	return func(a asmArgs) uint32 {
		if a.ops[vector].lane != 1 {
			return encFail("element %d", a.ops[vector].lane)
		}
		return op | reg(a.r(1))<<5 | reg(a.r(0))
	}
}

// zeroOperand checks the operand #0.0 of a comparison.
func zeroOperand(op asmOpnd) {
	if op.kind == opndFloat && (op.fp != 0 || math.Signbit(op.fp)) || op.kind == opndImm && op.imm != 0 {
		encFail("the number of a comparison is 0.0")
	}
}
