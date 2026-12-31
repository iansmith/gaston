package main

// asmreloc.go — the relocation operators of operands: which relocation each
// makes on which kind of instruction.

// asmReloc is the relocation that an operand asks for.
type asmReloc struct {
	typ uint32
	val asmValue
	rel string
}

// asmRelocOp has the relocation types of an operator, 0 where it cannot stand.
type asmRelocOp struct {
	adr, adrp, add, literal uint32
	ldst                    [5]uint32 // of loads and stores of 1, 2, 4, 8 and 16 bytes
	movw                    uint32
	shift                   int // of movw
}

var asmRelocOperators = map[string]*asmRelocOp{
	"lo12":       {add: 277, ldst: [5]uint32{278, 284, 285, 286, 299}},
	"pg_hi21":    {adrp: 275},
	"pg_hi21_nc": {adrp: 276},

	"abs_g0": {movw: 263}, "abs_g0_nc": {movw: 264},
	"abs_g1": {movw: 265, shift: 16}, "abs_g1_nc": {movw: 266, shift: 16},
	"abs_g2": {movw: 267, shift: 32}, "abs_g2_nc": {movw: 268, shift: 32}, "abs_g3": {movw: 269, shift: 48},
	"abs_g0_s": {movw: 270}, "abs_g1_s": {movw: 271, shift: 16}, "abs_g2_s": {movw: 272, shift: 32},
	"prel_g0": {movw: 287}, "prel_g0_nc": {movw: 288}, "prel_g1": {movw: 289, shift: 16}, "prel_g1_nc": {movw: 290, shift: 16},
	"prel_g2": {movw: 291, shift: 32}, "prel_g2_nc": {movw: 292, shift: 32}, "prel_g3": {movw: 293, shift: 48},

	"got":            {adrp: 311, literal: 309},
	"got_lo12":       {ldst: [5]uint32{3: 312}},
	"gotpage_lo15":   {ldst: [5]uint32{3: 313}},
	"gotoff_lo15":    {ldst: [5]uint32{3: 310}},
	"gotoff_g1":      {movw: 302, shift: 16},
	"gotoff_g0_nc":   {movw: 301},
	"tlsgd":          {adr: 512, adrp: 513},
	"tlsgd_lo12":     {add: 514},
	"tlsgd_g1":       {movw: 515, shift: 16},
	"tlsgd_g0_nc":    {movw: 516},
	"tlsldm":         {adr: 517, adrp: 518},
	"tlsldm_lo12_nc": {add: 519},

	"dtprel_g2": {movw: 523, shift: 32}, "dtprel_g1": {movw: 524, shift: 16}, "dtprel_g1_nc": {movw: 525, shift: 16},
	"dtprel_g0": {movw: 526}, "dtprel_g0_nc": {movw: 527}, "dtprel_hi12": {add: 528},
	"dtprel_lo12":    {add: 529, ldst: [5]uint32{531, 533, 535, 537, 572}},
	"dtprel_lo12_nc": {add: 530, ldst: [5]uint32{532, 534, 536, 538, 573}},

	"gottprel":       {adrp: 541, literal: 543},
	"gottprel_lo12":  {ldst: [5]uint32{3: 542}},
	"gottprel_g1":    {movw: 539, shift: 16},
	"gottprel_g0_nc": {movw: 540},

	"tprel_g2": {movw: 544, shift: 32}, "tprel_g1": {movw: 545, shift: 16}, "tprel_g1_nc": {movw: 546, shift: 16},
	"tprel_g0": {movw: 547}, "tprel_g0_nc": {movw: 548}, "tprel_hi12": {add: 549},
	"tprel_lo12":    {add: 550, ldst: [5]uint32{552, 554, 556, 558, 570}},
	"tprel_lo12_nc": {add: 551, ldst: [5]uint32{553, 555, 557, 559, 571}},

	"tlsdesc":           {adr: 561, adrp: 562, literal: 560},
	"tlsdesc_lo12":      {add: 564, ldst: [5]uint32{3: 563}},
	"tlsdesc_off_g1":    {movw: 565, shift: 16},
	"tlsdesc_off_g0_nc": {movw: 566},
}

// operator asks for the relocation of the operator of op, which pick chooses.
func (a asmArgs) operator(op asmOpnd, pick func(r *asmRelocOp) uint32) *asmRelocOp {
	r := asmRelocOperators[op.rel]
	if r == nil {
		r = asmMacOperators[op.rel]
	}
	if r == nil {
		encFail("a relocation operator is expected")
	}
	typ := pick(r)
	if typ == 0 {
		encFail("'%s' cannot stand here", asmRelName(op.rel))
	}
	*a.fix = asmReloc{typ, op.val, op.rel}
	return r
}

// target asks for a relocation of the type on the address that operand i is.
func (a asmArgs) target(i int, typ uint32) {
	op := a.ops[i]
	if op.rel != "" {
		encFail("'%s' cannot stand here", asmRelName(op.rel))
	}
	val := op.val
	if op.expr == nil {
		val = asmValue{n: op.imm}
	}
	*a.fix = asmReloc{typ, val, ""}
}

// withoutSymbol does what a relocation comes to for both systems when its
// value is of no one symbol: a difference of two is an error, and a number
// where a distance is expected is the distance, not an address, as with as.
// done is false if the relocation is still to be made.
func (r *asmReloc) withoutSymbol(word uint32) (out uint32, done bool, err *asmError) {
	switch {
	case r.val.sub != nil:
		return word, true, asmErrorf(0, "the difference of two symbols cannot be a relocation")
	case r.val.add != nil || !asmPCRelative(r.typ):
		return word, false, nil
	}
	word, bad := relocInsn(word, r.typ, 0, uint64(r.val.n))
	if bad != nil {
		return word, true, asmErrorf(0, "%s", bad)
	}
	return word, true, nil
}

func asmPCRelative(typ uint32) bool {
	switch typ {
	case rAArch64Call26, rAArch64Jump26, rAArch64CondBr19, rAArch64TstBr14, rAArch64LdPrelLo19, rAArch64AdrPrelLo21:
		return true
	}
	return false
}
