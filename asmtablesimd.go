package main

import (
	"fmt"
	"strings"
)

// asmtablesimd.go — Advanced SIMD and the cryptographic extensions. Most of
// these instructions exist for several arrangements of their vectors, which
// differ in the fields Q and size: the tables below give them once, with the
// list of arrangements, and each becomes a row of its own.

const bitQ = 1 << 30

// asmArr is an arrangement: its fields and the forms that belong to it.
type asmArr struct {
	name string
	q    uint32 // bit 30
	size uint32 // bits 23 and 22
	elem string // b, h, s, d
	wide string // the full vector of elements twice as large
	full string // the full vector of these elements
}

var asmArrs = map[string]asmArr{
	"8b": {"8b", 0, 0, "b", "8h", "16b"}, "16b": {"16b", bitQ, 0, "b", "8h", "16b"},
	"4h": {"4h", 0, 1 << 22, "h", "4s", "8h"}, "8h": {"8h", bitQ, 1 << 22, "h", "4s", "8h"},
	"2s": {"2s", 0, 2 << 22, "s", "2d", "4s"}, "4s": {"4s", bitQ, 2 << 22, "s", "2d", "4s"},
	"1d": {"1d", 0, 3 << 22, "d", "1q", "2d"}, "2d": {"2d", bitQ, 3 << 22, "d", "1q", "2d"},
}

func arrs(list string) []asmArr {
	var out []asmArr
	for _, name := range strings.Fields(list) {
		out = append(out, asmArrs[name])
	}
	return out
}

const (
	arrB   = "8b 16b"
	arrBH  = "8b 16b 4h 8h"
	arrBHS = "8b 16b 4h 8h 2s 4s"
	arrAll = "8b 16b 4h 8h 2s 4s 2d"
	arrHS  = "4h 8h 2s 4s"
	arrFP  = "2s 4s 2d"
	arrF16 = "4h 8h"
)

// scalarSizes are the size fields of the scalar forms.
var scalarSizes = map[string]uint32{"B": 0, "H": 1 << 22, "S": 2 << 22, "D": 3 << 22}

// imm5 is the field that names an element: its size and index.
func imm5(elem byte, lane int) uint32 {
	shift := strings.IndexByte("bhsd", elem)
	if lane >= 16>>shift {
		return encFail("element %d of %c", lane, elem)
	}
	return uint32(lane)<<(shift+1) | 1<<shift
}

// shiftField is immh:immb for elements of so many bits: left shifts count from
// zero, right shifts from the size down.
func shiftField(bits int, n int64, left bool) uint32 {
	if left {
		if n < 0 || n >= int64(bits) {
			return encFail("shift by %d in elements of %d bits", n, bits)
		}
		return uint32(bits+int(n)) << 16
	}
	if n < 1 || n > int64(bits) {
		return encFail("shift by %d in elements of %d bits", n, bits)
	}
	return uint32(2*bits-int(n)) << 16
}

func asmElemBits(elem string) int { return 8 << strings.IndexByte("bhsd", elem[0]|0x20) }

// expandImm8 finds the 8 bits that stand for a 64-bit number of bytes 00 and ff.
func expandImm8(n uint64) uint32 {
	out := uint32(0)
	for i := range 8 {
		switch n >> (8 * i) & 0xFF {
		case 0:
		case 0xFF:
			out |= 1 << i
		default:
			return encFail("%#x is not of bytes 0 and 0xff", n)
		}
	}
	return out
}

func imm8Fields(n uint32) uint32 { return n>>5<<16 | n&31<<5 }

// vectorImm is the field of an immediate of 8 bits, which may be negative.
func vectorImm(op asmOpnd) uint32 {
	if op.imm < -128 || op.imm > 255 {
		return encFail("immediate %d", op.imm)
	}
	return imm8Fields(uint32(op.imm) & 0xFF)
}

func asmRowsSIMD() []asmRow {
	var rows []asmRow
	add := func(name, form string, enc func(asmArgs) uint32) { rows = append(rows, asmRow{name, form, enc}) }
	exact := func(name, form string, word uint32) { add(name, form, regs(word)) }
	same := func(form string, n int) string { return strings.TrimSuffix(strings.Repeat(form+",", n), ",") }

	// ── three vectors of one arrangement ──
	three := []struct {
		name   string
		u, op  uint32
		arrs   string
		scalar string
	}{
		{"shadd", 0, 0, arrBHS, ""}, {"sqadd", 0, 1, arrAll, "BHSD"}, {"srhadd", 0, 2, arrBHS, ""}, {"shsub", 0, 4, arrBHS, ""},
		{"sqsub", 0, 5, arrAll, "BHSD"}, {"cmgt", 0, 6, arrAll, "D"}, {"cmge", 0, 7, arrAll, "D"}, {"sshl", 0, 8, arrAll, "D"},
		{"sqshl", 0, 9, arrAll, "BHSD"}, {"srshl", 0, 10, arrAll, "D"}, {"sqrshl", 0, 11, arrAll, "BHSD"}, {"smax", 0, 12, arrBHS, ""},
		{"smin", 0, 13, arrBHS, ""}, {"sabd", 0, 14, arrBHS, ""}, {"saba", 0, 15, arrBHS, ""}, {"add", 0, 16, arrAll, "D"},
		{"cmtst", 0, 17, arrAll, "D"}, {"mla", 0, 18, arrBHS, ""}, {"mul", 0, 19, arrBHS, ""}, {"smaxp", 0, 20, arrBHS, ""},
		{"sminp", 0, 21, arrBHS, ""}, {"sqdmulh", 0, 22, arrHS, "HS"}, {"addp", 0, 23, arrAll, ""},
		{"uhadd", 1, 0, arrBHS, ""}, {"uqadd", 1, 1, arrAll, "BHSD"}, {"urhadd", 1, 2, arrBHS, ""}, {"uhsub", 1, 4, arrBHS, ""},
		{"uqsub", 1, 5, arrAll, "BHSD"}, {"cmhi", 1, 6, arrAll, "D"}, {"cmhs", 1, 7, arrAll, "D"}, {"ushl", 1, 8, arrAll, "D"},
		{"uqshl", 1, 9, arrAll, "BHSD"}, {"urshl", 1, 10, arrAll, "D"}, {"uqrshl", 1, 11, arrAll, "BHSD"}, {"umax", 1, 12, arrBHS, ""},
		{"umin", 1, 13, arrBHS, ""}, {"uabd", 1, 14, arrBHS, ""}, {"uaba", 1, 15, arrBHS, ""}, {"sub", 1, 16, arrAll, "D"},
		{"cmeq", 1, 17, arrAll, "D"}, {"mls", 1, 18, arrBHS, ""}, {"pmul", 1, 19, arrB, ""}, {"umaxp", 1, 20, arrBHS, ""},
		{"uminp", 1, 21, arrBHS, ""}, {"sqrdmulh", 1, 22, arrHS, "HS"},
	}
	for _, t := range three {
		op := t.u<<29 | t.op<<11
		for _, r := range arrs(t.arrs) {
			exact(t.name, same(r.name, 3), 0x0E200400|op|r.q|r.size)
		}
		for _, s := range t.scalar {
			exact(t.name, same(string(s), 3), 0x5E200400|op|scalarSizes[string(s)])
		}
	}
	for _, r := range arrs(arrHS) {
		exact("sqrdmlah", same(r.name, 3), 0x2E008400|r.q|r.size)
		exact("sqrdmlsh", same(r.name, 3), 0x2E008C00|r.q|r.size)
	}
	for _, s := range []string{"H", "S"} {
		exact("sqrdmlah", same(s, 3), 0x7E008400|scalarSizes[s])
		exact("sqrdmlsh", same(s, 3), 0x7E008C00|scalarSizes[s])
	}
	for name, word := range map[string]uint32{
		"and": 0x0E201C00, "bic": 0x0E601C00, "orr": 0x0EA01C00, "orn": 0x0EE01C00,
		"eor": 0x2E201C00, "bsl": 0x2E601C00, "bit": 0x2EA01C00, "bif": 0x2EE01C00,
	} {
		for _, r := range arrs(arrB) {
			exact(name, same(r.name, 3), word|r.q)
		}
	}
	for _, r := range arrs(arrB) {
		add("mov", same(r.name, 2), func(a asmArgs) uint32 {
			return 0x0EA01C00 | r.q | reg(a.r(1))<<16 | reg(a.r(1))<<5 | reg(a.r(0))
		})
	}
	// Floating point: the bit a is bit 23, op the low bits of the opcode.
	for _, t := range []struct {
		name     string
		u, a, op uint32
		scalar   bool
	}{
		{"fmaxnm", 0, 0, 0, false}, {"fmla", 0, 0, 1, false}, {"fadd", 0, 0, 2, false}, {"fmulx", 0, 0, 3, true}, {"fcmeq", 0, 0, 4, true},
		{"fmax", 0, 0, 6, false}, {"frecps", 0, 0, 7, true}, {"fminnm", 0, 1, 0, false}, {"fmls", 0, 1, 1, false}, {"fsub", 0, 1, 2, false},
		{"fmin", 0, 1, 6, false}, {"frsqrts", 0, 1, 7, true}, {"fmaxnmp", 1, 0, 0, false}, {"faddp", 1, 0, 2, false}, {"fmul", 1, 0, 3, false},
		{"fcmge", 1, 0, 4, true}, {"facge", 1, 0, 5, true}, {"fmaxp", 1, 0, 6, false}, {"fdiv", 1, 0, 7, false}, {"fminnmp", 1, 1, 0, false},
		{"fabd", 1, 1, 2, true}, {"fcmgt", 1, 1, 4, true}, {"facgt", 1, 1, 5, true}, {"fminp", 1, 1, 6, false},
	} {
		word := t.u<<29 | t.a<<23 | t.op<<11
		for _, r := range arrs(arrFP) {
			exact(t.name, same(r.name, 3), 0x0E20C400|word|r.q|r.size&(1<<22))
		}
		for _, r := range arrs(arrF16) {
			exact(t.name, same(r.name, 3), 0x0E400400|word|r.q)
		}
		if t.scalar {
			exact(t.name, "S,S,S", 0x5E20C400|word)
			exact(t.name, "D,D,D", 0x5E60C400|word)
			exact(t.name, "H,H,H", 0x5E400400|word)
		}
	}

	// ── results of twice the width, and of half of it ──
	for _, t := range []struct {
		name  string
		u, op uint32
		shape string // of the operands: L long, W wide, N narrow
		arrs  string
	}{
		{"saddl", 0, 0, "L", arrBHS}, {"saddw", 0, 1, "W", arrBHS}, {"ssubl", 0, 2, "L", arrBHS}, {"ssubw", 0, 3, "W", arrBHS},
		{"addhn", 0, 4, "N", arrBHS}, {"sabal", 0, 5, "L", arrBHS}, {"subhn", 0, 6, "N", arrBHS}, {"sabdl", 0, 7, "L", arrBHS},
		{"smlal", 0, 8, "L", arrBHS}, {"sqdmlal", 0, 9, "L", arrHS}, {"smlsl", 0, 10, "L", arrBHS}, {"sqdmlsl", 0, 11, "L", arrHS},
		{"smull", 0, 12, "L", arrBHS}, {"sqdmull", 0, 13, "L", arrHS}, {"pmull", 0, 14, "L", "8b 16b 1d 2d"},
		{"uaddl", 1, 0, "L", arrBHS}, {"uaddw", 1, 1, "W", arrBHS}, {"usubl", 1, 2, "L", arrBHS}, {"usubw", 1, 3, "W", arrBHS},
		{"raddhn", 1, 4, "N", arrBHS}, {"uabal", 1, 5, "L", arrBHS}, {"rsubhn", 1, 6, "N", arrBHS}, {"uabdl", 1, 7, "L", arrBHS},
		{"umlal", 1, 8, "L", arrBHS}, {"umlsl", 1, 10, "L", arrBHS}, {"umull", 1, 12, "L", arrBHS},
	} {
		for _, r := range arrs(t.arrs) {
			name := t.name
			if r.q != 0 {
				name += "2"
			}
			form := map[string]string{"L": r.wide + "," + r.name + "," + r.name, "W": r.wide + "," + r.wide + "," + r.name, "N": r.name + "," + r.wide + "," + r.wide}[t.shape]
			exact(name, form, 0x0E200000|t.u<<29|t.op<<12|r.q|r.size)
		}
		if strings.HasPrefix(t.name, "sqdm") {
			exact(t.name, "S,H,H", 0x5E600000|t.op<<12)
			exact(t.name, "D,S,S", 0x5EA00000|t.op<<12)
		}
	}

	// ── one vector ──
	type misc struct {
		name   string
		u, op  uint32
		arrs   string
		scalar string
	}
	for _, t := range []misc{
		{"rev64", 0, 0, arrBHS, ""}, {"rev16", 0, 1, arrB, ""}, {"suqadd", 0, 3, arrAll, "BHSD"}, {"cls", 0, 4, arrBHS, ""}, {"cnt", 0, 5, arrB, ""},
		{"sqabs", 0, 7, arrAll, "BHSD"}, {"abs", 0, 11, arrAll, "D"},
		{"rev32", 1, 0, arrBH, ""}, {"usqadd", 1, 3, arrAll, "BHSD"}, {"clz", 1, 4, arrBHS, ""}, {"not", 1, 5, arrB, ""}, {"mvn", 1, 5, arrB, ""},
		{"sqneg", 1, 7, arrAll, "BHSD"}, {"neg", 1, 11, arrAll, "D"},
	} {
		op := t.u<<29 | t.op<<12
		for _, r := range arrs(t.arrs) {
			exact(t.name, same(r.name, 2), 0x0E200800|op|r.q|r.size)
		}
		for _, s := range t.scalar {
			exact(t.name, same(string(s), 2), 0x5E200800|op|scalarSizes[string(s)])
		}
	}
	for _, r := range arrs(arrB) {
		exact("rbit", same(r.name, 2), 0x2E605800|r.q)
	}
	// Comparisons with zero.
	for name, op := range map[string]uint32{"cmgt": 0x8000, "cmeq": 0x9000, "cmlt": 0xA000, "cmge": 1<<29 | 0x8000, "cmle": 1<<29 | 0x9000} {
		withZero := func(word uint32) func(asmArgs) uint32 {
			return func(a asmArgs) uint32 { zeroOperand(a.ops[2]); return word | reg(a.r(1))<<5 | reg(a.r(0)) }
		}
		for _, r := range arrs(arrAll) {
			add(name, same(r.name, 2)+",#", withZero(0x0E200800|op|r.q|r.size))
		}
		add(name, "D,D,#", withZero(0x5EE00800|op))
		// And in floating point.
		op += 0x4000
		for _, r := range arrs(arrFP) {
			add("f"+name, same(r.name, 2)+",f#", withZero(0x0EA00800|op|r.q|r.size&(1<<22)))
		}
		for _, r := range arrs(arrF16) {
			add("f"+name, same(r.name, 2)+",f#", withZero(0x0EF80800|op|r.q))
		}
		add("f"+name, "S,S,f#", withZero(0x5EA00800|op))
		add("f"+name, "D,D,f#", withZero(0x5EE00800|op))
		add("f"+name, "H,H,f#", withZero(0x5EF80800|op))
	}
	// Pairs added into elements of twice the width.
	for name, op := range map[string]uint32{"saddlp": 0x2000, "sadalp": 0x6000, "uaddlp": 1<<29 | 0x2000, "uadalp": 1<<29 | 0x6000} {
		for _, r := range arrs(arrBHS) {
			to := map[string]string{"8b": "4h", "16b": "8h", "4h": "2s", "8h": "4s", "2s": "1d", "4s": "2d"}[r.name]
			exact(name, to+","+r.name, 0x0E200800|op|r.q|r.size)
		}
	}
	// Narrowing, and shll.
	for _, r := range arrs(arrBHS) {
		two := ""
		if r.q != 0 {
			two = "2"
		}
		exact("xtn"+two, r.name+","+r.wide, 0x0E212800|r.q|r.size)
		exact("sqxtn"+two, r.name+","+r.wide, 0x0E214800|r.q|r.size)
		exact("sqxtun"+two, r.name+","+r.wide, 0x2E212800|r.q|r.size)
		exact("uqxtn"+two, r.name+","+r.wide, 0x2E214800|r.q|r.size)
		add("shll"+two, r.wide+","+r.name+",#", func(a asmArgs) uint32 {
			if a.n(2) != asmElemBits(r.elem) {
				return encFail("shift by %d, which is not the size of an element", a.n(2))
			}
			return 0x2E213800 | r.q | r.size | reg(a.r(1))<<5 | reg(a.r(0))
		})
	}
	for i, form := range []string{"B,H", "H,S", "S,D"} {
		size := uint32(i) << 22
		exact("sqxtn", form, 0x5E214800|size)
		exact("sqxtun", form, 0x7E212800|size)
		exact("uqxtn", form, 0x7E214800|size)
	}
	for _, c := range []struct {
		narrow, wide string
		word         uint32
	}{{"4h,4s", "4s,4h", 0}, {"8h,4s", "4s,8h", bitQ}, {"2s,2d", "2d,2s", 1 << 22}, {"4s,2d", "2d,4s", bitQ | 1<<22}} {
		two := ""
		if c.word&bitQ != 0 {
			two = "2"
		}
		exact("fcvtn"+two, c.narrow, 0x0E216800|c.word)
		exact("fcvtl"+two, c.wide, 0x0E217800|c.word)
		if c.word&(1<<22) != 0 {
			exact("fcvtxn"+two, c.narrow, 0x2E216800|c.word)
		} else {
			exact("bfcvtn"+two, c.narrow, 0x0EA16800|c.word)
		}
	}
	exact("fcvtxn", "S,D", 0x7E616800)
	// Floating point.
	for _, t := range []struct {
		name     string
		u, a, op uint32
		scalar   bool
	}{
		{"frintn", 0, 0, 0x18, false}, {"frintm", 0, 0, 0x19, false}, {"fcvtns", 0, 0, 0x1A, true}, {"fcvtms", 0, 0, 0x1B, true}, {"fcvtas", 0, 0, 0x1C, true},
		{"scvtf", 0, 0, 0x1D, true}, {"fabs", 0, 1, 0x0F, false}, {"frintp", 0, 1, 0x18, false}, {"frintz", 0, 1, 0x19, false}, {"fcvtps", 0, 1, 0x1A, true},
		{"fcvtzs", 0, 1, 0x1B, true}, {"frecpe", 0, 1, 0x1D, true}, {"frinta", 1, 0, 0x18, false}, {"frintx", 1, 0, 0x19, false}, {"fcvtnu", 1, 0, 0x1A, true},
		{"fcvtmu", 1, 0, 0x1B, true}, {"fcvtau", 1, 0, 0x1C, true}, {"ucvtf", 1, 0, 0x1D, true}, {"fneg", 1, 1, 0x0F, false}, {"frinti", 1, 1, 0x19, false},
		{"fcvtpu", 1, 1, 0x1A, true}, {"fcvtzu", 1, 1, 0x1B, true}, {"frsqrte", 1, 1, 0x1D, true}, {"fsqrt", 1, 1, 0x1F, false},
	} {
		word := t.u<<29 | t.a<<23 | t.op<<12
		for _, r := range arrs(arrFP) {
			exact(t.name, same(r.name, 2), 0x0E200800|word|r.q|r.size&(1<<22))
		}
		for _, r := range arrs(arrF16) {
			exact(t.name, same(r.name, 2), 0x0E780800|word|r.q)
		}
		if t.scalar {
			exact(t.name, "S,S", 0x5E200800|word)
			exact(t.name, "D,D", 0x5E600800|word)
			exact(t.name, "H,H", 0x5E780800|word)
		}
	}
	for name, word := range map[string]uint32{"frint32z": 0x0E21E800, "frint32x": 0x2E21E800, "frint64z": 0x0E21F800, "frint64x": 0x2E21F800} {
		for _, r := range arrs(arrFP) {
			exact(name, same(r.name, 2), word|r.q|r.size&(1<<22))
		}
	}
	exact("frecpx", "S,S", 0x5EA1F800)
	exact("frecpx", "D,D", 0x5EE1F800)
	exact("frecpx", "H,H", 0x5EF9F800)
	for _, r := range arrs("2s 4s") {
		exact("urecpe", same(r.name, 2), 0x0EA1C800|r.q)
		exact("ursqrte", same(r.name, 2), 0x2EA1C800|r.q)
	}

	// ── across the elements of a vector ──
	for name, op := range map[string]uint32{
		"saddlv": 0x3000, "smaxv": 0xA000, "sminv": 0x1A000, "addv": 0x1B000, "uaddlv": 1<<29 | 0x3000, "umaxv": 1<<29 | 0xA000, "uminv": 1<<29 | 0x1A000,
	} {
		for _, r := range arrs("8b 16b 4h 8h 4s") {
			to := strings.ToUpper(r.elem)
			if strings.HasSuffix(name, "lv") {
				to = map[string]string{"B": "H", "H": "S", "S": "D"}[to]
			}
			exact(name, to+","+r.name, 0x0E300800|op|r.q|r.size)
		}
	}
	for name, op := range map[string]uint32{"fmaxnmv": 0xC000, "fmaxv": 0xF000, "fminnmv": 1<<23 | 0xC000, "fminv": 1<<23 | 0xF000} {
		exact(name, "S,4s", 0x6E300800|op)
		exact(name, "H,4h", 0x0E300800|op)
		exact(name, "H,8h", 0x4E300800|op)
	}
	exact("addp", "D,2d", 0x5EF1B800)
	for name, op := range map[string]uint32{"fmaxnmp": 0xC800, "faddp": 0xD800, "fmaxp": 0xF800, "fminnmp": 0x80C800, "fminp": 0x80F800} {
		exact(name, "S,2s", 0x7E300000|op)
		exact(name, "D,2d", 0x7E700000|op)
		exact(name, "H,2h", 0x5E300000|op)
	}

	// ── elements: dup, ins, umov, smov and what mov is of them ──
	for _, r := range arrs(arrAll) {
		gp := "w"
		if r.elem == "d" {
			gp = "x"
		}
		add("dup", r.name+","+r.elem+"[]", func(a asmArgs) uint32 {
			return 0x0E000400 | r.q | imm5(r.elem[0], a.ops[1].lane)<<16 | reg(a.r(1))<<5 | reg(a.r(0))
		})
		exact("dup", r.name+","+gp, 0x0E000C00|r.q|imm5(r.elem[0], 0)<<16)
	}
	for _, elem := range []string{"b", "h", "s", "d"} {
		e, scalar, gp := elem[0], strings.ToUpper(elem), "w"
		if elem == "d" {
			gp = "x"
		}
		for _, name := range []string{"dup", "mov"} {
			add(name, scalar+","+elem+"[]", func(a asmArgs) uint32 {
				return 0x5E000400 | imm5(e, a.ops[1].lane)<<16 | reg(a.r(1))<<5 | reg(a.r(0))
			})
		}
		for _, name := range []string{"ins", "mov"} {
			add(name, elem+"[],"+gp, func(a asmArgs) uint32 {
				return 0x4E001C00 | imm5(e, a.ops[0].lane)<<16 | reg(a.r(1))<<5 | reg(a.r(0))
			})
			add(name, elem+"[],"+elem+"[]", func(a asmArgs) uint32 {
				from := imm5(e, a.ops[1].lane) &^ (1 << strings.IndexByte("bhsd", e))
				return 0x6E000400 | imm5(e, a.ops[0].lane)<<16 | from>>1<<11 | reg(a.r(1))<<5 | reg(a.r(0))
			})
		}
		get := func(word uint32) func(asmArgs) uint32 {
			return func(a asmArgs) uint32 { return word | imm5(e, a.ops[1].lane)<<16 | reg(a.r(1))<<5 | reg(a.r(0)) }
		}
		umov := uint32(0x0E003C00)
		if elem == "d" {
			umov |= bitQ
		}
		add("umov", gp+","+elem+"[]", get(umov))
		if elem == "s" || elem == "d" {
			add("mov", gp+","+elem+"[]", get(umov))
		}
		if elem != "d" {
			add("smov", "x,"+elem+"[]", get(0x4E002C00))
			if elem != "s" {
				add("smov", "w,"+elem+"[]", get(0x0E002C00))
			}
		}
	}

	// ── permutations ──
	for _, r := range arrs(arrB) {
		add("ext", same(r.name, 3)+",#", func(a asmArgs) uint32 {
			n := a.n(3)
			if n < 0 || n >= 16 || r.q == 0 && n >= 8 {
				return encFail("byte %d of a vector", n)
			}
			return 0x2E000000 | r.q | reg(a.r(2))<<16 | uint32(n)<<11 | reg(a.r(1))<<5 | reg(a.r(0))
		})
		for n := range uint32(4) {
			form := fmt.Sprintf("%s,{16b*%d},%s", r.name, n+1, r.name)
			exact("tbl", form, 0x0E000000|r.q|n<<13)
			exact("tbx", form, 0x0E001000|r.q|n<<13)
		}
	}
	for i, name := range []string{"uzp1", "trn1", "zip1", "", "uzp2", "trn2", "zip2"} {
		if name != "" {
			for _, r := range arrs(arrAll) {
				exact(name, same(r.name, 3), 0x0E000800|uint32(i+1)<<12|r.q|r.size)
			}
		}
	}

	// ── shifts by a number ──
	shift := func(name, form string, word uint32, bits int, left bool) {
		add(name, form+",#", func(a asmArgs) uint32 {
			return word | shiftField(bits, a.ops[2].imm, left) | reg(a.r(1))<<5 | reg(a.r(0))
		})
	}
	for _, t := range []struct {
		name   string
		u, op  uint32
		left   bool
		scalar string
	}{
		{"sshr", 0, 0, false, "D"}, {"ssra", 0, 2, false, "D"}, {"srshr", 0, 4, false, "D"}, {"srsra", 0, 6, false, "D"},
		{"shl", 0, 10, true, "D"}, {"sqshl", 0, 14, true, "BHSD"},
		{"ushr", 1, 0, false, "D"}, {"usra", 1, 2, false, "D"}, {"urshr", 1, 4, false, "D"}, {"ursra", 1, 6, false, "D"},
		{"sri", 1, 8, false, "D"}, {"sli", 1, 10, true, "D"}, {"sqshlu", 1, 12, true, "BHSD"}, {"uqshl", 1, 14, true, "BHSD"},
	} {
		op := t.u<<29 | t.op<<11
		for _, r := range arrs(arrAll) {
			shift(t.name, same(r.name, 2), 0x0F000400|op|r.q, asmElemBits(r.elem), t.left)
		}
		for _, s := range t.scalar {
			shift(t.name, same(string(s), 2), 0x5F000400|op, asmElemBits(string(s)), t.left)
		}
	}
	for name, op := range map[string]uint32{
		"shrn": 0x8000, "rshrn": 0x8800, "sqshrn": 0x9000, "sqrshrn": 0x9800,
		"sqshrun": 1<<29 | 0x8000, "sqrshrun": 1<<29 | 0x8800, "uqshrn": 1<<29 | 0x9000, "uqrshrn": 1<<29 | 0x9800,
	} {
		for _, r := range arrs(arrBHS) {
			two := ""
			if r.q != 0 {
				two = "2"
			}
			shift(name+two, r.name+","+r.wide, 0x0F000400|op|r.q, asmElemBits(r.elem), false)
		}
		if strings.HasPrefix(name[1:], "q") {
			for _, form := range []string{"B,H", "H,S", "S,D"} {
				shift(name, form, 0x5F000400|op, asmElemBits(form[:1]), false)
			}
		}
	}
	for _, r := range arrs(arrBHS) {
		two := ""
		if r.q != 0 {
			two = "2"
		}
		form := r.wide + "," + r.name
		size := uint32(asmElemBits(r.elem)) << 16
		shift("sshll"+two, form, 0x0F00A400|r.q, asmElemBits(r.elem), true)
		shift("ushll"+two, form, 0x2F00A400|r.q, asmElemBits(r.elem), true)
		exact("sxtl"+two, form, 0x0F00A400|r.q|size)
		exact("uxtl"+two, form, 0x2F00A400|r.q|size)
	}
	for name, op := range map[string]uint32{"scvtf": 0xE000, "fcvtzs": 0xF800, "ucvtf": 1<<29 | 0xE000, "fcvtzu": 1<<29 | 0xF800} {
		for _, r := range arrs(arrF16 + " " + arrFP) {
			shift(name, same(r.name, 2), 0x0F000400|op|r.q, asmElemBits(r.elem), false)
		}
		for _, s := range []string{"H", "S", "D"} {
			shift(name, same(s, 2), 0x5F000400|op, asmElemBits(s), false)
		}
	}

	// ── immediates ──
	for name, op := range map[string]uint32{"movi": 0, "mvni": 1 << 29, "orr": 0x1000, "bic": 1<<29 | 0x1000} {
		for _, r := range arrs(arrHS) {
			limit, base := 24, uint32(0x0F000400)
			if r.elem == "h" {
				limit, base = 8, 0x0F008400
			}
			enc := func(a asmArgs) uint32 {
				by := 0
				if s := a.opt(2); s != nil {
					by = int(s.imm)
				}
				if by < 0 || by > limit || by%8 != 0 {
					return encFail("shift by %d", by)
				}
				return base | op | r.q | uint32(by/8)<<13 | vectorImm(a.ops[1]) | reg(a.r(0))
			}
			add(name, r.name+",#,lsl?", enc)
			if r.elem == "s" && op&0x1000 == 0 {
				add(name, r.name+",#,msl", func(a asmArgs) uint32 {
					by := a.ops[2].imm
					if by != 8 && by != 16 {
						return encFail("shift by %d", by)
					}
					return 0x0F00C400 | op | r.q | uint32(by/16)<<12 | vectorImm(a.ops[1]) | reg(a.r(0))
				})
			}
		}
	}
	for _, r := range arrs(arrB) {
		add("movi", r.name+",#,lsl?", func(a asmArgs) uint32 {
			if s := a.opt(2); s != nil && s.imm != 0 {
				return encFail("shift by %d", s.imm)
			}
			return 0x0F00E400 | r.q | vectorImm(a.ops[1]) | reg(a.r(0))
		})
	}
	add("movi", "D,#", func(a asmArgs) uint32 { return 0x2F00E400 | imm8Fields(expandImm8(uint64(a.ops[1].imm))) | reg(a.r(0)) })
	add("movi", "2d,#", func(a asmArgs) uint32 { return 0x6F00E400 | imm8Fields(expandImm8(uint64(a.ops[1].imm))) | reg(a.r(0)) })
	for form, word := range map[string]uint32{"2s": 0x0F00F400, "4s": 0x4F00F400, "2d": 0x6F00F400, "4h": 0x0F00FC00, "8h": 0x4F00FC00} {
		add("fmov", form+",f#", func(a asmArgs) uint32 { return word | imm8Fields(fpImm8(a.ops[1])) | reg(a.r(0)) })
	}

	// ── by an element ──
	// element puts the register and the index of the operand 2 into Rm, M, L and H.
	element := func(word uint32, elem byte) func(asmArgs) uint32 {
		return func(a asmArgs) uint32 {
			lane, m := uint32(a.ops[2].lane), a.r(2)
			w := word | reg(a.r(1))<<5 | reg(a.r(0))
			switch {
			case int(lane) >= 16>>strings.IndexByte("bhsd", elem):
				return encFail("element %d of %c", lane, elem)
			case elem == 'h':
				if m > 15 {
					return encFail("an element of v%d: only v0 to v15 can be there", m)
				}
				return w | lane&3<<20 | lane>>2<<11 | reg(m)<<16
			case elem == 's':
				return w | lane&1<<21 | lane>>1<<11 | reg(m)<<16
			}
			return w | lane<<11 | reg(m)<<16
		}
	}
	for _, t := range []struct {
		name   string
		u, op  uint32
		scalar bool
	}{{"mla", 1, 0x0, false}, {"mls", 1, 0x4, false}, {"mul", 0, 0x8, false}, {"sqdmulh", 0, 0xC, true}, {"sqrdmulh", 0, 0xD, true}, {"sqrdmlah", 1, 0xD, true}, {"sqrdmlsh", 1, 0xF, true}} {
		word := t.u<<29 | t.op<<12
		for _, r := range arrs(arrHS) {
			add(t.name, same(r.name, 2)+","+r.elem+"[]", element(0x0F000000|word|r.q|r.size, r.elem[0]))
		}
		if t.scalar {
			add(t.name, "H,H,h[]", element(0x5F400000|word, 'h'))
			add(t.name, "S,S,s[]", element(0x5F800000|word, 's'))
		}
	}
	for _, t := range []struct {
		name  string
		u, op uint32
	}{
		{"smlal", 0, 2}, {"smlsl", 0, 6}, {"smull", 0, 10}, {"umlal", 1, 2}, {"umlsl", 1, 6}, {"umull", 1, 10}, {"sqdmlal", 0, 3}, {"sqdmlsl", 0, 7}, {"sqdmull", 0, 11},
	} {
		word := t.u<<29 | t.op<<12
		for _, r := range arrs(arrHS) {
			name := t.name
			if r.q != 0 {
				name += "2"
			}
			add(name, r.wide+","+r.name+","+r.elem+"[]", element(0x0F000000|word|r.q|r.size, r.elem[0]))
		}
		if strings.HasPrefix(t.name, "sq") {
			add(t.name, "S,H,h[]", element(0x5F400000|word, 'h'))
			add(t.name, "D,S,s[]", element(0x5F800000|word, 's'))
		}
	}
	for name, word := range map[string]uint32{"fmla": 0x1000, "fmls": 0x5000, "fmul": 0x9000, "fmulx": 1<<29 | 0x9000} {
		for _, r := range arrs(arrFP) {
			add(name, same(r.name, 2)+","+r.elem+"[]", element(0x0F800000|word|r.q|r.size&(1<<22), r.elem[0]))
		}
		for _, r := range arrs(arrF16) {
			add(name, same(r.name, 2)+",h[]", element(0x0F000000|word|r.q, 'h'))
		}
		add(name, "S,S,s[]", element(0x5F800000|word, 's'))
		add(name, "D,D,d[]", element(0x5FC00000|word, 'd'))
		add(name, "H,H,h[]", element(0x5F000000|word, 'h'))
	}

	// ── products of small elements (dot products, matrices, bfloat16, fmlal) ──
	for _, q := range []struct {
		b, s, h string
		q       uint32
	}{{"8b", "2s", "4h", 0}, {"16b", "4s", "8h", bitQ}} {
		for name, op := range map[string][2]uint32{"sdot": {0x0E809400, 0x0F80E000}, "udot": {0x2E809400, 0x2F80E000}, "usdot": {0x0E809C00, 0x0F80F000}, "sudot": {0, 0x0F00F000}} {
			if op[0] != 0 {
				exact(name, q.s+","+q.b+","+q.b, op[0]|q.q)
			}
			add(name, q.s+","+q.b+",4b[]", element(op[1]|q.q, 's'))
		}
		exact("bfdot", q.s+","+q.h+","+q.h, 0x2E40FC00|q.q)
		add("bfdot", q.s+","+q.h+",2h[]", element(0x0F40F000|q.q, 's'))
		half := map[string]string{"2s": "2h", "4s": "4h"}[q.s]
		for name, op := range map[string][2]uint32{"fmlal": {0x0E20EC00, 0x0F800000}, "fmlsl": {0x0EA0EC00, 0x0F804000}, "fmlal2": {0x2E20CC00, 0x2F808000}, "fmlsl2": {0x2EA0CC00, 0x2F80C000}} {
			exact(name, q.s+","+half+","+half, op[0]|q.q)
			add(name, q.s+","+half+",h[]", element(op[1]|q.q, 'h'))
		}
	}
	for name, word := range map[string]uint32{"smmla": 0x4E80A400, "ummla": 0x6E80A400, "usmmla": 0x4E80AC00} {
		exact(name, "4s,16b,16b", word)
	}
	exact("bfmmla", "4s,8h,8h", 0x6E40EC00)
	for name, op := range map[string]uint32{"bfmlalb": 0, "bfmlalt": bitQ} {
		exact(name, "4s,8h,8h", 0x2EC0FC00|op)
		add(name, "4s,8h,h[]", element(0x0FC0F000|op, 'h'))
	}
	// Complex numbers.
	for _, r := range arrs(arrF16 + " " + arrFP) {
		add("fcmla", same(r.name, 3)+",#", func(a asmArgs) uint32 {
			n := a.n(3)
			if n < 0 || n > 270 || n%90 != 0 {
				return encFail("rotation by %d", n)
			}
			return 0x2E00C400 | r.q | r.size | uint32(n/90)<<11 | reg(a.r(2))<<16 | reg(a.r(1))<<5 | reg(a.r(0))
		})
		add("fcadd", same(r.name, 3)+",#", func(a asmArgs) uint32 {
			n := a.n(3)
			if n != 90 && n != 270 {
				return encFail("rotation by %d", n)
			}
			return 0x2E00E400 | r.q | r.size | uint32(n/270)<<12 | reg(a.r(2))<<16 | reg(a.r(1))<<5 | reg(a.r(0))
		})
		if r.elem == "d" || r.name == "2s" {
			continue
		}
		add("fcmla", same(r.name, 2)+","+r.elem+"[],#", func(a asmArgs) uint32 {
			n, lane := a.n(3), a.ops[2].lane
			pairs := map[string]int{"4h": 2, "8h": 4, "4s": 2}[r.name]
			if n < 0 || n > 270 || n%90 != 0 || lane >= pairs {
				return encFail("rotation by %d, element %d", n, lane)
			}
			word := 0x2F001000 | r.q | r.size | uint32(n/90)<<13 | reg(a.r(2))<<16 | reg(a.r(1))<<5 | reg(a.r(0))
			if r.elem == "s" {
				return word | uint32(lane)<<11
			}
			return word | uint32(lane&1)<<21 | uint32(lane>>1)<<11
		})
	}

	// ── loads and stores of structures ──
	for n := 1; n <= 4; n++ {
		type multiple struct {
			count int
			op    uint32
		}
		list := []multiple{{n, map[int]uint32{2: 8, 3: 4, 4: 0}[n]}}
		if n == 1 {
			list = []multiple{{1, 7}, {2, 10}, {3, 6}, {4, 2}}
		}
		for i, name := range []string{fmt.Sprintf("st%d", n), fmt.Sprintf("ld%d", n)} {
			load := uint32(i) << 22
			for _, m := range list {
				for _, r := range arrs("8b 16b 4h 8h 2s 4s 1d 2d") {
					if r.name == "1d" && n > 1 {
						continue
					}
					bytes := 8 * m.count
					if r.q != 0 {
						bytes *= 2
					}
					rows = append(rows, structRows(name, fmt.Sprintf("{%s*%d}", r.name, m.count), 0x0C000000|load|m.op<<12|r.q|r.size>>12, bytes)...)
				}
			}
			for e, elem := range []string{"b", "h", "s", "d"} {
				word := 0x0D000000 | load | uint32((n-1)>>1)<<13 | uint32((n-1)&1)<<21 | uint32(min(e, 2))<<14
				if elem == "d" {
					word |= 1 << 10
				}
				for _, row := range structRows(name, fmt.Sprintf("{%s*%d}[]", elem, n), word, n<<e) {
					plain := row.enc
					row.enc = func(a asmArgs) uint32 {
						lane := a.ops[0].lane
						if lane >= 16>>e {
							return encFail("element %d of %s", lane, elem)
						}
						at := uint32(lane << e) // the byte: Q, S and size
						return plain(a) | at>>3<<30 | at>>2&1<<12 | at&3<<10
					}
					rows = append(rows, row)
				}
			}
		}
		for _, r := range arrs("8b 16b 4h 8h 2s 4s 1d 2d") {
			word := 0x0D40C000 | uint32((n-1)>>1)<<13 | uint32((n-1)&1)<<21 | r.q | r.size>>12
			rows = append(rows, structRows(fmt.Sprintf("ld%dr", n), fmt.Sprintf("{%s*%d}", r.name, n), word, n*asmElemBits(r.elem)/8)...)
		}
	}

	// ── cryptography ──
	exact("aese", "16b,16b", 0x4E284800)
	exact("aesd", "16b,16b", 0x4E285800)
	exact("aesmc", "16b,16b", 0x4E286800)
	exact("aesimc", "16b,16b", 0x4E287800)
	exact("sha1c", "Q,S,4s", 0x5E000000)
	exact("sha1p", "Q,S,4s", 0x5E001000)
	exact("sha1m", "Q,S,4s", 0x5E002000)
	exact("sha1su0", "4s,4s,4s", 0x5E003000)
	exact("sha256h", "Q,Q,4s", 0x5E004000)
	exact("sha256h2", "Q,Q,4s", 0x5E005000)
	exact("sha256su1", "4s,4s,4s", 0x5E006000)
	exact("sha1h", "S,S", 0x5E280800)
	exact("sha1su1", "4s,4s", 0x5E281800)
	exact("sha256su0", "4s,4s", 0x5E282800)
	exact("sha512h", "Q,Q,2d", 0xCE608000)
	exact("sha512h2", "Q,Q,2d", 0xCE608400)
	exact("sha512su1", "2d,2d,2d", 0xCE608800)
	exact("sha512su0", "2d,2d", 0xCEC08000)
	exact("rax1", "2d,2d,2d", 0xCE608C00)
	exact("eor3", "16b,16b,16b,16b", 0xCE000000)
	exact("bcax", "16b,16b,16b,16b", 0xCE200000)
	add("xar", "2d,2d,2d,#", func(a asmArgs) uint32 {
		return 0xCE800000 | reg(a.r(2))<<16 | a.field(3, 6, 10) | reg(a.r(1))<<5 | reg(a.r(0))
	})
	exact("sm3ss1", "4s,4s,4s,4s", 0xCE400000)
	for i, name := range []string{"sm3tt1a", "sm3tt1b", "sm3tt2a", "sm3tt2b"} {
		add(name, "4s,4s,s[]", func(a asmArgs) uint32 {
			if a.ops[2].lane > 3 {
				return encFail("element %d of s", a.ops[2].lane)
			}
			return 0xCE408000 | uint32(i)<<10 | uint32(a.ops[2].lane)<<12 | reg(a.r(2))<<16 | reg(a.r(1))<<5 | reg(a.r(0))
		})
	}
	exact("sm3partw1", "4s,4s,4s", 0xCE60C000)
	exact("sm3partw2", "4s,4s,4s", 0xCE60C400)
	exact("sm4ekey", "4s,4s,4s", 0xCE60C800)
	exact("sm4e", "4s,4s", 0xCEC08400)
	return rows
}

// structRows are the forms of a load or store of the registers of a list: at an
// address, and with the number of bytes or a register added to it afterwards.
func structRows(name, list string, word uint32, bytes int) []asmRow {
	at := func(a asmArgs) uint32 {
		if a.ops[1].hasImm {
			return encFail("this address has no offset")
		}
		return word | a.base(1) | reg(a.r(0))
	}
	return []asmRow{
		{name, list + ",mem", at},
		{name, list + ",mem,#", func(a asmArgs) uint32 {
			if a.n(2) != bytes {
				return encFail("the address moves by the %d bytes of the access", bytes)
			}
			return at(a) | 1<<23 | 31<<16
		}},
		{name, list + ",mem,x", func(a asmArgs) uint32 {
			if a.r(2) == regXZR {
				return encFail("the zero register is not an offset")
			}
			return at(a) | 1<<23 | reg(a.r(2))<<16
		}},
	}
}
