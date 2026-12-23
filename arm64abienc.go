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
	return 0x8B200000 | uint32(rm)<<16 | 3<<13 | uint32(rn)<<5 | uint32(rd)
}

// encUXTW encodes MOV Wd, Wn, which clears the upper 32 bits of Xd.
func encUXTW(rd, rn int) uint32 {
	return 0x2A0003E0 | uint32(rn)<<16 | uint32(rd)
}

// encLDRpost and encSTRpost encode LDR/STR Xt, [Xn], #imm (post-index).
func encLDRpost(rt, rn, imm int) uint32 {
	return 0xF8400400 | uint32(imm&0x1FF)<<12 | uint32(rn)<<5 | uint32(rt)
}

func encSTRpost(rt, rn, imm int) uint32 {
	return 0xF8000400 | uint32(imm&0x1FF)<<12 | uint32(rn)<<5 | uint32(rt)
}

// encFMADDD and encFMADDS encode FMADD Vd, Vn, Vm, Va: Vd = Va + Vn*Vm.
func encFMADDD(rd, rn, rm, ra int) uint32 {
	return 0x1F400000 | uint32(rm)<<16 | uint32(ra)<<10 | uint32(rn)<<5 | uint32(rd)
}

func encFMADDS(rd, rn, rm, ra int) uint32 {
	return 0x1F000000 | uint32(rm)<<16 | uint32(ra)<<10 | uint32(rn)<<5 | uint32(rd)
}
