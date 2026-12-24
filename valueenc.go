package main

// valueenc.go — ARM64 encoders and emission helpers for value conversions
// (integer extension, FP rounding, int↔FP) and 128-bit shifts.

const condMI = 4 // N set: FP less than, false when unordered

// encFCMPED: FCMPE Dn, Dm, which unlike FCMP also signals for a quiet NaN.
func encFCMPED(dn, dm int) uint32 { return 0x1E602010 | reg(dm)<<16 | reg(dn)<<5 }

// encFCVTZSW: FCVTZS Wd, Dn; encFCVTZUW: FCVTZU Wd, Dn; encFCVTZUX: FCVTZU Xd, Dn.
func encFCVTZSW(rd, dn int) uint32 { return 0x1E780000 | reg(dn)<<5 | reg(rd) }
func encFCVTZUW(rd, dn int) uint32 { return 0x1E790000 | reg(dn)<<5 | reg(rd) }
func encFCVTZUX(rd, dn int) uint32 { return 0x9E790000 | reg(dn)<<5 | reg(rd) }

// encFCVTtoward: FCVTMS, or FCVTPS if up is set, of Dn to Wd, or to Xd if wide
// is set.
func encFCVTtoward(rd, dn int, up, wide bool) uint32 {
	op := uint32(0x1E700000)
	if up {
		op = 0x1E680000
	}
	if wide {
		op |= 1 << 31
	}
	return op | reg(dn)<<5 | reg(rd)
}

// encSCVTFS: SCVTF Sd, Xn; encUCVTFD: UCVTF Dd, Xn; encUCVTFS: UCVTF Sd, Xn.
func encSCVTFS(fd, rn int) uint32 { return 0x9E220000 | reg(rn)<<5 | reg(fd) }
func encUCVTFD(fd, rn int) uint32 { return 0x9E630000 | reg(rn)<<5 | reg(fd) }
func encUCVTFS(fd, rn int) uint32 { return 0x9E230000 | reg(rn)<<5 | reg(fd) }

// encMADD: MADD Xd, Xn, Xm, Xa — Xd = Xa + Xn*Xm.
func encMADD(rd, rn, rm, ra int) uint32 {
	return 0x9B000000 | reg(rm)<<16 | reg(ra)<<10 | reg(rn)<<5 | reg(rd)
}

// fpRound rounds the double in Dfd to single precision when t is TypeFloat.
// For + - * / on operands that are themselves single precision this gives the
// same result as the single-precision instruction, because a double has more
// than twice the digits of a float.
func (g *elfGen) fpRound(fd int, t TypeKind) {
	if t == TypeFloat {
		g.cb.emit(encFCVTDS(fd, fd))
		g.cb.emit(encFCVTSD(fd, fd))
	}
	if isHalf(t) {
		g.halfFromDouble(fd, t)
		g.halfToDouble(fd, t)
	}
}

// emitIntToFP converts the 64-bit integer in Xrn to FP type t in Dfd. A float
// is produced by one rounding, straight to single precision.
func (g *elfGen) emitIntToFP(fd, rn int, unsigned bool, t TypeKind) {
	switch {
	case t == TypeFloat && unsigned:
		g.cb.emit(encUCVTFS(fd, rn))
	case t == TypeFloat:
		g.cb.emit(encSCVTFS(fd, rn))
	case unsigned:
		g.cb.emit(encUCVTFD(fd, rn))
	default:
		g.cb.emit(encSCVTFD(fd, rn))
	}
	if t == TypeFloat {
		g.cb.emit(encFCVTSD(fd, fd))
	}
	if isHalf(t) {
		g.fpRound(fd, t)
	}
}

// emitFPToInt converts Dfn to integer type t in Xrd, truncating toward zero.
func (g *elfGen) emitFPToInt(rd, fn int, t TypeKind) {
	switch {
	case t == TypeUnsignedLong:
		g.cb.emit(encFCVTZUX(rd, fn))
	case !isNarrowInt(t):
		g.cb.emit(encFCVTZSD(rd, fn))
	case isUnsignedType(t):
		g.cb.emit(encFCVTZUW(rd, fn))
	default:
		g.cb.emit(encFCVTZSW(rd, fn))
	}
	g.extend(rd, t)
}

// emit128Shift emits a 128-bit shift by the count in Src2 (0 to 127).
//
// The half the bits move out of is shifted by n mod 64 and contributes
// "x >> 1 >> (63 - n)" (or the mirror image) to the other half, which is also
// right for n mod 64 == 0. Bit 6 of the count then selects a further move by a
// whole word.
func (g *elfGen) emit128Shift(q Quad) {
	g.load128(q.Src1, regX0, regX1) // X0 = lo, X1 = hi
	g.load(q.Src2, regX2)           // X2 = n
	cb := g.cb
	cb.emit(encMVN(regX3, regX2)) // X3 = 63 - n (mod 64)
	if q.Op == IR128Shl {
		cb.emit(encUBFM(regX4, regX0, 1, 63))
		cb.emit(encLSRV(regX4, regX4, regX3)) // bits carried into hi
		cb.emit(encLSLV(regX1, regX1, regX2))
		cb.emit(encORR(regX1, regX1, regX4))
		cb.emit(encLSLV(regX0, regX0, regX2))
		cb.emit(encUBFM(regX2, regX2, 6, 6))
		cb.emit(encCMPimm0(regX2))
		cb.emit(encCSEL(regX1, regX0, regX1, condNE))
		cb.emit(encCSEL(regX0, regXZR, regX0, condNE))
	} else {
		cb.emit(encUBFM(regX4, regX1, 63, 62))
		cb.emit(encLSLV(regX4, regX4, regX3)) // bits carried into lo
		cb.emit(encLSRV(regX0, regX0, regX2))
		cb.emit(encORR(regX0, regX0, regX4))
		fill := regXZR
		if q.Op == IR128AShr {
			fill = regX5
			cb.emit(encASR(regX5, regX1, 63))
			cb.emit(encASRV(regX1, regX1, regX2))
		} else {
			cb.emit(encLSRV(regX1, regX1, regX2))
		}
		cb.emit(encUBFM(regX2, regX2, 6, 6))
		cb.emit(encCMPimm0(regX2))
		cb.emit(encCSEL(regX0, regX1, regX0, condNE))
		cb.emit(encCSEL(regX1, fill, regX1, condNE))
	}
	g.store128(regX0, regX1, q.Dst)
}

// emitCondNegate128 negates X0:X1 (lo:hi) if mask, 0 or -1, is all ones.
func (g *elfGen) emitCondNegate128(mask int) {
	g.cb.emit(encEOR(regX0, regX0, mask))
	g.cb.emit(encEOR(regX1, regX1, mask))
	g.cb.emit(encSUBS(regX0, regX0, mask))
	g.cb.emit(encSBC(regX1, regX1, mask))
}

// emit128ToFP converts a 128-bit integer to floating point. A magnitude of 64
// bits or more is first normalized to 64 bits, with the bits shifted out ORed
// into the lowest one, so that the single conversion rounds correctly.
func (g *elfGen) emit128ToFP(q Quad) {
	cb := g.cb
	g.load128(q.Src1, regX0, regX1)
	cb.emit(encMOVZ(regX5, 0, 0))
	if q.Op == IRI128ToFP {
		cb.emit(encASR(regX5, regX1, 63))
		g.emitCondNegate128(regX5)
	}
	small, done := g.newLabel(), g.newLabel()
	cb.emitCBZ(regX1, small)
	cb.emit(encCLZ(regX2, regX1)) // X2 = s, 0..63
	cb.emit(encMVN(regX3, regX2))
	cb.emit(encUBFM(regX4, regX0, 1, 63))
	cb.emit(encLSRV(regX4, regX4, regX3)) // lo >> (64 - s)
	cb.emit(encLSLV(regX1, regX1, regX2))
	cb.emit(encORR(regX1, regX1, regX4))
	cb.emit(encLSLV(regX0, regX0, regX2))
	cb.emit(encCMPimm0(regX0))
	cb.emit(encCSET(regX0, condNE))
	cb.emit(encORR(regX0, regX0, regX1))
	g.emitIntToFP(0, regX0, true, q.TypeHint)
	cb.emitMOVimm(regX3, 1023+64)
	cb.emit(encSUBreg(regX3, regX3, regX2))
	cb.emit(encLSLimm(regX3, regX3, 52)) // bits of 2^(64-s)
	cb.emit(encFMOVfromGP(1, regX3))
	cb.emit(encFMULD(0, 0, 1))
	if q.TypeHint == TypeFloat { // 2^128 is a double, but infinity as a float
		cb.emit(encFCVTDS(0, 0))
		cb.emit(encFCVTSD(0, 0))
	}
	if isHalf(q.TypeHint) {
		g.fpRound(0, q.TypeHint)
	}
	cb.emitB(done)
	cb.defineLabel(small)
	g.emitIntToFP(0, regX0, true, q.TypeHint)
	cb.defineLabel(done)
	if q.Op == IRI128ToFP {
		nonneg := g.newLabel()
		cb.emitCBZ(regX5, nonneg)
		cb.emit(encFNEGD(0, 0))
		cb.defineLabel(nonneg)
	}
	g.fpStore(0, q.Dst)
}

// emitFPTo128 converts floating point to a 128-bit integer: the magnitude is
// split exactly into multiples of 2^64 and the rest.
func (g *elfGen) emitFPTo128(q Quad) {
	cb := g.cb
	g.fpLoad(q.Src1, 0)
	cb.emit(encFMOVtoGP(regX5, 0))
	cb.emit(encASR(regX5, regX5, 63)) // X5 = -1 if negative
	cb.emit(encFABSD(0, 0))
	cb.emit(encMOVZ(regX2, (1023-64)<<4, 48)) // 2^-64
	cb.emit(encFMOVfromGP(1, regX2))
	cb.emit(encFMULD(1, 0, 1))
	cb.emit(encFCVTZUX(regX1, 1))
	cb.emit(encUCVTFD(1, regX1))
	cb.emit(encMOVZ(regX2, (1023+64)<<4, 48)) // 2^64
	cb.emit(encFMOVfromGP(2, regX2))
	cb.emit(encFMULD(1, 1, 2))
	cb.emit(encFSUBD(0, 0, 1))
	cb.emit(encFCVTZUX(regX0, 0))
	g.emitCondNegate128(regX5)
	g.store128(regX0, regX1, q.Dst)
}
