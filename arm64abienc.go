package main

// Instruction encoders used by the calling-convention code (callconv.go).

const (
	regX10 = 10
	regX11 = 11
	regX12 = 12
	regX13 = 13
	regX17 = 17 // IP1 — scratch for out-of-range frame offsets
)

// encADDext encodes ADD Xd, Xn, Xm, UXTX. Unlike the shifted-register form,
// Rd and Rn 31 mean SP.
func encADDext(rd, rn, rm int) uint32 {
	return 0x8B200000 | reg(rm)<<16 | 3<<13 | reg(rn)<<5 | reg(rd)
}

// encUXTW encodes MOV Wd, Wn, which clears the upper 32 bits of Xd.
func encUXTW(rd, rn int) uint32 {
	return 0x2A0003E0 | reg(rn)<<16 | reg(rd)
}

// encLDRpost and encSTRpost encode LDR/STR Xt, [Xn], #imm (post-index).
func encLDRpost(rt, rn, imm int) uint32 {
	return 0xF8400400 | sfield("post-index offset", imm, 1, 9)<<12 | reg(rn)<<5 | reg(rt)
}

func encSTRpost(rt, rn, imm int) uint32 {
	return 0xF8000400 | sfield("post-index offset", imm, 1, 9)<<12 | reg(rn)<<5 | reg(rt)
}

// encFMADDD and encFMADDS encode FMADD Vd, Vn, Vm, Va: Vd = Va + Vn*Vm.
func encFMADDD(rd, rn, rm, ra int) uint32 {
	return 0x1F400000 | reg(rm)<<16 | reg(ra)<<10 | reg(rn)<<5 | reg(rd)
}

func encFMADDS(rd, rn, rm, ra int) uint32 {
	return 0x1F000000 | reg(rm)<<16 | reg(ra)<<10 | reg(rn)<<5 | reg(rd)
}
