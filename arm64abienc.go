package main

// Instruction encoders used by the calling-convention code (callconv.go).

const (
	regX10 = 10
	regX11 = 11
	regX12 = 12
	regX17 = 17 // IP1 — scratch for out-of-range frame offsets
)

// encADDext encodes ADD Xd, Xn, Xm, UXTX. Unlike the shifted-register form,
// Rd and Rn 31 mean SP.
func encADDext(rd, rn, rm int) uint32 {
	return 0x8B200000 | uint32(rm)<<16 | 3<<13 | uint32(rn)<<5 | uint32(rd)
}
