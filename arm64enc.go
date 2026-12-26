// arm64enc.go — ARM64 instruction encoder for gaston's ELF code generator.
// Each function encodes one instruction form and returns the 32-bit word.
// Instructions are stored little-endian (encoding/binary handles the byte swap).
//
// An encoder never truncates: a register, immediate, offset or shift that does
// not fit its field is a panic with an encError, which the code generator
// reports as an error of the function it was compiling.
package main

import (
	"fmt"
	"math/bits"
)

// encError is the panic value of an encoder whose operand does not fit.
type encError string

func (e encError) Error() string { return string(e) }

func encFail(format string, args ...any) uint32 {
	panic(encError(fmt.Sprintf(format, args...)))
}

// reg returns the field of register r.
func reg(r int) uint32 {
	if r < 0 || r > 31 {
		return encFail("register %d does not exist", r)
	}
	return uint32(r)
}

// cond4 returns a condition or NZCV field.
func cond4(c int) uint32 {
	if c < 0 || c > 15 {
		return encFail("condition %d does not exist", c)
	}
	return uint32(c)
}

// ufield returns v as an unsigned field of the given width.
func ufield(what string, v, width int) uint32 {
	if v < 0 || v >= 1<<width {
		return encFail("%s %d does not fit in %d bits", what, v, width)
	}
	return uint32(v)
}

// sfield returns v/scale as a signed field of the given width.
func sfield(what string, v, scale, width int) uint32 {
	if q := v / scale; v%scale != 0 || q < -1<<(width-1) || q >= 1<<(width-1) {
		return encFail("%s %d is not a multiple of %d in %d signed bits", what, v, scale, width)
	}
	return uint32(v/scale) & (1<<width - 1)
}

// uoff returns the 12-bit offset field of a load or store of size bytes.
func uoff(byteOff, size int) uint32 {
	if byteOff < 0 || byteOff%size != 0 || byteOff/size >= 1<<12 {
		return encFail("offset %d of a %d-byte access is not a multiple of %d below %d", byteOff, size, size, size<<12)
	}
	return uint32(byteOff / size)
}

// movShift returns the hw field of MOVZ, MOVK and MOVN.
func movShift(shift int) uint32 {
	if shift < 0 || shift > 48 || shift%16 != 0 {
		return encFail("shift %d of a 16-bit immediate", shift)
	}
	return uint32(shift / 16)
}

// sysField returns the field of a system register, one of the sys constants.
func sysField(sysreg int) uint32 {
	if sysreg&^(0x7FFF<<5) != 0 {
		return encFail("system register %#x", sysreg)
	}
	return uint32(sysreg)
}

// ARM64 register numbers.
const (
	regX0  = 0
	regX1  = 1
	regX2  = 2
	regX3  = 3
	regX4  = 4
	regX5  = 5
	regX8  = 8  // Linux syscall number register
	regX9  = 9  // scratch for global address pool loads
	regX16 = 16 // IP0 — intra-procedure scratch (used for indirect calls)
	regX19 = 19 // callee-saved (used inside helper functions)
	regX20 = 20
	regX21 = 21
	regX22 = 22
	regX23 = 23
	regX24 = 24
	regFP  = 29 // X29 — frame pointer
	regLR  = 30 // X30 — link register
	regXZR = 31 // zero register (source / result-discard context)
	regSP  = 31 // stack pointer (load/store base context)
)

// ARM64 condition codes for B.cond and CSET.
const (
	condEQ = 0  // equal              (Z=1)
	condNE = 1  // not equal          (Z=0)
	condHS = 2  // unsigned ≥  (CS)   (C=1)
	condLO = 3  // unsigned <  (CC)   (C=0)
	condVS = 6  // overflow set (V=1)  — unordered after FCMP (NaN)
	condVC = 7  // overflow clear (V=0) — ordered after FCMP (not NaN)
	condHI = 8  // unsigned >          (C=1, Z=0)
	condLS = 9  // unsigned ≤          (C=0 or Z=1)
	condGE = 10 // signed ≥           (N=V)
	condLT = 11 // signed <            (N≠V)
	condGT = 12 // signed >            (Z=0, N=V)
	condLE = 13 // signed ≤            (Z=1 or N≠V)
)

// encMOVZ encodes MOVZ Xd, #imm16, LSL #shift.
// shift must be 0, 16, 32, or 48.
func encMOVZ(rd, imm16, shift int) uint32 {
	return 0xD2800000 | movShift(shift)<<21 | ufield("immediate", imm16, 16)<<5 | reg(rd)
}

// encMOVK encodes MOVK Xd, #imm16, LSL #shift.
func encMOVK(rd, imm16, shift int) uint32 {
	return 0xF2800000 | movShift(shift)<<21 | ufield("immediate", imm16, 16)<<5 | reg(rd)
}

// encLDRuoff encodes LDR Xt, [Xn, #byteOff] (unsigned 12-bit scaled offset).
// byteOff must be 0..32760 and divisible by 8.
func encLDRuoff(rt, rn, byteOff int) uint32 {
	return 0xF9400000 | uoff(byteOff, 8)<<10 | reg(rn)<<5 | reg(rt)
}

// encSTRuoff encodes STR Xt, [Xn, #byteOff] (unsigned 12-bit scaled offset).
func encSTRuoff(rt, rn, byteOff int) uint32 {
	return 0xF9000000 | uoff(byteOff, 8)<<10 | reg(rn)<<5 | reg(rt)
}

// encLDRQuoff encodes LDR Qt, [Xn, #byteOff] (unsigned 12-bit scaled offset, 128-bit SIMD).
// byteOff must be 0..65520 and divisible by 16. AArch64 DDI 0487: size=00, V=1, opc=11.
func encLDRQuoff(rt, rn, byteOff int) uint32 {
	return 0x3DC00000 | uoff(byteOff, 16)<<10 | reg(rn)<<5 | reg(rt)
}

// encSTRQuoff encodes STR Qt, [Xn, #byteOff] (unsigned 12-bit scaled offset, 128-bit SIMD).
// byteOff must be 0..65520 and divisible by 16. AArch64 DDI 0487: size=00, V=1, opc=10.
func encSTRQuoff(rt, rn, byteOff int) uint32 {
	return 0x3D800000 | uoff(byteOff, 16)<<10 | reg(rn)<<5 | reg(rt)
}

// encADDreg encodes ADD Xd, Xn, Xm (shifted register, LSL #0).
func encADDreg(rd, rn, rm int) uint32 {
	return 0x8B000000 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encSUBreg encodes SUB Xd, Xn, Xm (shifted register, LSL #0).
// NOTE: when Rd=31, this encodes XZR (not SP). Do NOT use for SP arithmetic.
func encSUBreg(rd, rn, rm int) uint32 {
	return 0xCB000000 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encSUBext encodes SUB Xd, Xn, Xm, UXTX (extended-register form).
// Unlike encSUBreg, Rd=31 targets SP (not XZR), making this correct for SP arithmetic.
func encSUBext(rd, rn, rm int) uint32 {
	return 0xCB200000 | reg(rm)<<16 | (3 << 13) | reg(rn)<<5 | reg(rd)
}

// encMUL encodes MUL Xd, Xn, Xm (= MADD Xd, Xn, Xm, XZR).
func encMUL(rd, rn, rm int) uint32 {
	return 0x9B000000 | reg(rm)<<16 | reg(regXZR)<<10 | reg(rn)<<5 | reg(rd)
}

// encMSUB encodes MSUB Xd, Xn, Xm, Xa (Xd = Xa - Xn*Xm).
func encMSUB(rd, rn, rm, ra int) uint32 {
	return 0x9B008000 | reg(rm)<<16 | reg(ra)<<10 | reg(rn)<<5 | reg(rd)
}

// encSDIV encodes SDIV Xd, Xn, Xm (signed divide, Xd = Xn / Xm).
func encSDIV(rd, rn, rm int) uint32 {
	return 0x9AC00C00 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encUDIV encodes UDIV Xd, Xn, Xm (unsigned divide).
func encUDIV(rd, rn, rm int) uint32 {
	return 0x9AC00800 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encCMPreg encodes CMP Xn, Xm (= SUBS XZR, Xn, Xm; sets flags for Xn−Xm).
func encCMPreg(rn, rm int) uint32 {
	return 0xEB00001F | reg(rm)<<16 | reg(rn)<<5
}

// encCMPimm0 encodes CMP Xn, #0 (= SUBS XZR, Xn, #0).
func encCMPimm0(rn int) uint32 {
	return 0xF100001F | reg(rn)<<5
}

// encLSLimm encodes LSL Xd, Xn, #shift (= UBFM Xd, Xn, #(64-shift), #(63-shift)).
func encLSLimm(rd, rn, shift int) uint32 {
	if shift < 0 || shift > 63 {
		return encFail("shift %d of a 64-bit register", shift)
	}
	immr := (64 - shift) & 63
	imms := 63 - shift
	return 0xD3400000 | ufield("bit position", immr, 6)<<16 | ufield("bit position", imms, 6)<<10 | reg(rn)<<5 | reg(rd)
}

// encB encodes B label (unconditional branch). imm26 is signed word offset.
func encB(imm26 int) uint32 {
	return 0x14000000 | sfield("branch offset", imm26, 1, 26)
}

// encBL encodes BL label (branch with link). imm26 is signed word offset.
func encBL(imm26 int) uint32 {
	return 0x94000000 | sfield("branch offset", imm26, 1, 26)
}

// encBR encodes BR Xn (unconditional branch to register, no link). rn is the register index (0–30).
func encBR(rn int) uint32 {
	return 0xD61F0000 | reg(rn)<<5
}

// encBLR encodes BLR Xn (branch with link to register). rn is the register index (0–30).
func encBLR(rn int) uint32 {
	return 0xD63F0000 | reg(rn)<<5
}

// encBcond encodes B.cond label. imm19 is signed word offset, cond is a cond* constant.
func encBcond(cond, imm19 int) uint32 {
	return 0x54000000 | sfield("branch offset", imm19, 1, 19)<<5 | cond4(cond)
}

// encRET encodes RET (return via LR = X30).
func encRET() uint32 {
	return 0xD65F03C0
}

// invertCond returns the condition that holds exactly when cond does not.
func invertCond(cond int) int {
	if cond < 0 || cond > 13 { // AL and NV have no opposite
		encFail("condition %d cannot be inverted", cond)
	}
	return cond ^ 1
}

// encCSET encodes CSET Xd, cond (= CSINC Xd, XZR, XZR, NOT(cond)).
// Xd = 1 if condition is true, else 0.
func encCSET(rd, cond int) uint32 {
	return 0x9A9F07E0 | cond4(invertCond(cond))<<12 | reg(rd)
}

// encSTP encodes STP Xt1, Xt2, [Xn, #byteOff] (signed 7-bit scaled offset, ±512).
// byteOff must be divisible by 8.
func encSTP(rt1, rt2, rn, byteOff int) uint32 {
	return 0xA9000000 | sfield("offset of a register pair", byteOff, 8, 7)<<15 | reg(rt2)<<10 | reg(rn)<<5 | reg(rt1)
}

// encLDP encodes LDP Xt1, Xt2, [Xn, #byteOff].
func encLDP(rt1, rt2, rn, byteOff int) uint32 {
	return 0xA9400000 | sfield("offset of a register pair", byteOff, 8, 7)<<15 | reg(rt2)<<10 | reg(rn)<<5 | reg(rt1)
}

// encSVC encodes SVC #imm16.
func encSVC(imm16 int) uint32 {
	return 0xD4000001 | ufield("immediate", imm16, 16)<<5
}

// encSTRBuoff encodes STRB Wt, [Xn, #byteOff] (unsigned 12-bit byte offset).
func encSTRBuoff(rt, rn, byteOff int) uint32 {
	return 0x39000000 | uoff(byteOff, 1)<<10 | reg(rn)<<5 | reg(rt)
}

// encLDRBuoff encodes LDRB Wt, [Xn, #byteOff] (unsigned 12-bit byte offset; zero-extends to 64 bits).
func encLDRBuoff(rt, rn, byteOff int) uint32 {
	return 0x39400000 | uoff(byteOff, 1)<<10 | reg(rn)<<5 | reg(rt)
}

// encLDRSBuoff encodes LDRSB Xt, [Xn, #byteOff] (unsigned 12-bit byte offset; sign-extends to 64 bits).
func encLDRSBuoff(rt, rn, byteOff int) uint32 {
	return 0x39800000 | uoff(byteOff, 1)<<10 | reg(rn)<<5 | reg(rt)
}

// encCBZ encodes CBZ Xt, label. imm19 is signed word offset.
func encCBZ(rt, imm19 int) uint32 {
	return 0xB4000000 | sfield("branch offset", imm19, 1, 19)<<5 | reg(rt)
}

// encCBNZ encodes CBNZ Xt, label. imm19 is signed word offset.
func encCBNZ(rt, imm19 int) uint32 {
	return 0xB5000000 | sfield("branch offset", imm19, 1, 19)<<5 | reg(rt)
}

// encNEG encodes NEG Xd, Xn (= SUB Xd, XZR, Xn).
func encNEG(rd, rn int) uint32 {
	return 0xCB0003E0 | reg(rn)<<16 | reg(rd)
}

// encMOVreg encodes MOV Xd, Xn (= ORR Xd, XZR, Xn, LSL #0).
func encMOVreg(rd, rn int) uint32 {
	return 0xAA0003E0 | reg(rn)<<16 | reg(rd)
}

// encADDimm encodes ADD Xd, Xn, #imm12 (no shift, imm12 ∈ [0, 4095]).
// When Xn = SP (31), this uses SP as source; when Xd = SP (31), sets SP.
func encADDimm(rd, rn, imm12 int) uint32 {
	return 0x91000000 | ufield("immediate", imm12, 12)<<10 | reg(rn)<<5 | reg(rd)
}

// encADDimmLSL12 encodes ADD Xd, Xn, #imm12, LSL #12.
func encADDimmLSL12(rd, rn, imm12 int) uint32 { return encADDimm(rd, rn, imm12) | 1<<22 }

// encSUBimmLSL12 encodes SUB Xd, Xn, #imm12, LSL #12.
func encSUBimmLSL12(rd, rn, imm12 int) uint32 { return encSUBimm(rd, rn, imm12) | 1<<22 }

// encSUBimm encodes SUB Xd, Xn, #imm12 (no shift).
func encSUBimm(rd, rn, imm12 int) uint32 {
	return 0xD1000000 | ufield("immediate", imm12, 12)<<10 | reg(rn)<<5 | reg(rd)
}

// encAND encodes AND Xd, Xn, Xm (shifted register, LSL #0).
func encAND(rd, rn, rm int) uint32 {
	return 0x8A000000 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encORR encodes ORR Xd, Xn, Xm (shifted register, LSL #0).
func encORR(rd, rn, rm int) uint32 {
	return 0xAA000000 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encEOR encodes EOR Xd, Xn, Xm (shifted register, LSL #0).
func encEOR(rd, rn, rm int) uint32 {
	return 0xCA000000 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encMVN encodes MVN Xd, Xm (= ORN Xd, XZR, Xm; bitwise NOT).
func encMVN(rd, rm int) uint32 {
	return 0xAA2003E0 | reg(rm)<<16 | reg(rd)
}

// encLSLV encodes LSL Xd, Xn, Xm (variable left shift).
func encLSLV(rd, rn, rm int) uint32 {
	return 0x9AC02000 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encASRV encodes ASR Xd, Xn, Xm (arithmetic right shift, variable).
func encASRV(rd, rn, rm int) uint32 {
	return 0x9AC02800 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encMOVN encodes MOVN Xd, #imm16, LSL #shift (move NOT of immediate).
// Result = ~(imm16 << (hw*16)). MOVN Xd, #0 → Xd = -1.
func encMOVN(rd, imm16, shift int) uint32 {
	return 0x92800000 | movShift(shift)<<21 | ufield("immediate", imm16, 16)<<5 | reg(rd)
}

// encADR encodes ADR Xd, #byteOff (PC-relative address, ±1 MB).
// byteOff is the signed byte offset from the ADR instruction to the target.
func encADR(rd, byteOff int) uint32 {
	imm := sfield("address offset", byteOff, 1, 21)
	return 0x10000000 | imm&3<<29 | imm>>2<<5 | reg(rd)
}

// encADRP encodes ADRP Xd, #pages: Xd = the page of this instruction plus
// pages of 4 KiB.
func encADRP(rd, pages int) uint32 {
	imm := sfield("page offset", pages, 1, 21)
	return 0x90000000 | imm&3<<29 | imm>>2<<5 | reg(rd)
}

// encADDsxtw encodes ADD Xd, Xn, Wm, SXTW. Rd and Rn 31 mean SP.
func encADDsxtw(rd, rn, rm int) uint32 {
	return 0x8B200000 | reg(rm)<<16 | 6<<13 | reg(rn)<<5 | reg(rd)
}

// encLSRimm encodes LSR Xd, Xn, #shift (= UBFM Xd, Xn, #shift, #63).
func encLSRimm(rd, rn, shift int) uint32 {
	return 0xD3400000 | ufield("shift", shift, 6)<<16 | 63<<10 | reg(rn)<<5 | reg(rd)
}

// encLSRV encodes LSR Xd, Xn, Xm (logical shift right, variable; unsigned >>).
func encLSRV(rd, rn, rm int) uint32 {
	return 0x9AC02400 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encSTRWuoff encodes STR Wt, [Xn, #byteOff] (unsigned 12-bit word offset; stores 32 bits).
func encSTRWuoff(rt, rn, byteOff int) uint32 {
	return 0xB9000000 | uoff(byteOff, 4)<<10 | reg(rn)<<5 | reg(rt)
}

// encLDRWuoff encodes LDR Wt, [Xn, #byteOff] (unsigned 12-bit word offset; zero-extends 32→64).
func encLDRWuoff(rt, rn, byteOff int) uint32 {
	return 0xB9400000 | uoff(byteOff, 4)<<10 | reg(rn)<<5 | reg(rt)
}

// encLDRSWuoff encodes LDRSW Xt, [Xn, #byteOff] (unsigned 12-bit word offset; sign-extends 32→64).
func encLDRSWuoff(rt, rn, byteOff int) uint32 {
	return 0xB9800000 | uoff(byteOff, 4)<<10 | reg(rn)<<5 | reg(rt)
}

// encSTRH encodes STRH Wt, [Xn, #byteOff] (unsigned 12-bit halfword offset).
func encSTRH(rt, rn, byteOff int) uint32 {
	return 0x79000000 | uoff(byteOff, 2)<<10 | reg(rn)<<5 | reg(rt)
}

// encLDRH encodes LDRH Wt, [Xn, #byteOff] (unsigned 12-bit halfword offset; zero-extends).
func encLDRH(rt, rn, byteOff int) uint32 {
	return 0x79400000 | uoff(byteOff, 2)<<10 | reg(rn)<<5 | reg(rt)
}

// encLDRSH encodes LDRSH Xt, [Xn, #byteOff] (unsigned 12-bit halfword offset; sign-extends to 64 bits).
func encLDRSH(rt, rn, byteOff int) uint32 {
	return 0x79800000 | uoff(byteOff, 2)<<10 | reg(rn)<<5 | reg(rt)
}

// ── floating-point instruction encoders (double precision, scalar) ─────────────

// encFADDD encodes FADD Dd, Dn, Dm (64-bit double precision addition).
func encFADDD(rd, rn, rm int) uint32 {
	return 0x1E602800 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encFSUBD encodes FSUB Dd, Dn, Dm.
func encFSUBD(rd, rn, rm int) uint32 {
	return 0x1E603800 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encFMULD encodes FMUL Dd, Dn, Dm.
func encFMULD(rd, rn, rm int) uint32 {
	return 0x1E600800 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encFDIVD encodes FDIV Dd, Dn, Dm.
func encFDIVD(rd, rn, rm int) uint32 {
	return 0x1E601800 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encFNEGD encodes FNEG Dd, Dn (negate).
func encFNEGD(rd, rn int) uint32 {
	return 0x1E614000 | reg(rn)<<5 | reg(rd)
}

// encFABSD encodes FABS Dd, Dn (absolute value).
func encFABSD(rd, rn int) uint32 {
	return 0x1E60C000 | reg(rn)<<5 | reg(rd)
}

// encFMOVDD encodes FMOV Dd, Dn (FP register copy).
func encFMOVDD(rd, rn int) uint32 {
	return 0x1E604000 | reg(rn)<<5 | reg(rd)
}

// encFCMPD encodes FCMP Dn, Dm (sets flags; V=1 if either is NaN).
func encFCMPD(rn, rm int) uint32 {
	return 0x1E602000 | reg(rm)<<16 | reg(rn)<<5
}

// encFCMPDzero encodes FCMP Dn, #0.0.
func encFCMPDzero(rn int) uint32 {
	return 0x1E602008 | reg(rn)<<5
}

// encSCVTFD encodes SCVTF Dd, Xn (signed int64 → double).
func encSCVTFD(rd, rn int) uint32 {
	return 0x9E620000 | reg(rn)<<5 | reg(rd)
}

// encFCVTZSD encodes FCVTZS Xd, Dn (double → signed int64, truncate toward zero).
func encFCVTZSD(rd, rn int) uint32 {
	return 0x9E780000 | reg(rn)<<5 | reg(rd)
}

// encFMOVtoGP encodes FMOV Xd, Dn (move from FP register to GP register).
func encFMOVtoGP(rd, rn int) uint32 {
	return 0x9E660000 | reg(rn)<<5 | reg(rd)
}

// encFMOVfromGP encodes FMOV Dd, Xn (move from GP register to FP register).
func encFMOVfromGP(rd, rn int) uint32 {
	return 0x9E670000 | reg(rn)<<5 | reg(rd)
}

// encFMOVtoTop encodes FMOV Vd.D[1], Xn: the upper half of Vd, the rest unchanged.
func encFMOVtoTop(rd, rn int) uint32 {
	return 0x9EAF0000 | reg(rn)<<5 | reg(rd)
}

// encLDRDuoff encodes LDR Dt, [Xn, #byteOff] (double, unsigned 12-bit scaled offset).
// byteOff must be 0..32760 and divisible by 8.
func encLDRDuoff(rt, rn, byteOff int) uint32 {
	return 0xFD400000 | uoff(byteOff, 8)<<10 | reg(rn)<<5 | reg(rt)
}

// encSTRDuoff encodes STR Dt, [Xn, #byteOff] (double, unsigned 12-bit scaled offset).
func encSTRDuoff(rt, rn, byteOff int) uint32 {
	return 0xFD000000 | uoff(byteOff, 8)<<10 | reg(rn)<<5 | reg(rt)
}

// encLDRSuoff encodes LDR St, [Xn, #byteOff] (single-precision float, unsigned 12-bit scaled offset).
// byteOff must be 0..16380 and divisible by 4.
func encLDRSuoff(rt, rn, byteOff int) uint32 {
	return 0xBD400000 | uoff(byteOff, 4)<<10 | reg(rn)<<5 | reg(rt)
}

// encSTRSuoff encodes STR St, [Xn, #byteOff] (single-precision float, unsigned 12-bit scaled offset).
func encSTRSuoff(rt, rn, byteOff int) uint32 {
	return 0xBD000000 | uoff(byteOff, 4)<<10 | reg(rn)<<5 | reg(rt)
}

// encFCVTDS encodes FCVT Sd, Dn (double → single precision conversion).
func encFCVTDS(rd, rn int) uint32 {
	return 0x1E624000 | reg(rn)<<5 | reg(rd)
}

// encFCVTSD encodes FCVT Dd, Sn (single → double precision conversion).
func encFCVTSD(rd, rn int) uint32 {
	return 0x1E22C000 | reg(rn)<<5 | reg(rd)
}

// encUXTH encodes UXTH Xd, Xn (zero-extend halfword to 64-bit = UBFM Xd, Xn, #0, #15).
func encUXTH(rd, rn int) uint32 { return 0xD3403C00 | reg(rn)<<5 | reg(rd) }

// encREV16 encodes REV16 Wd, Wn (32-bit: reverse bytes within each 16-bit halfword).
// Used for __builtin_bswap16.
func encREV16(rd, rn int) uint32 {
	return 0x5AC00400 | reg(rn)<<5 | reg(rd)
}

// encREV32 encodes REV Wd, Wn (32-bit: reverse all 4 bytes = bswap32).
func encREV32(rd, rn int) uint32 {
	return 0x5AC00800 | reg(rn)<<5 | reg(rd)
}

// encREV64 encodes REV Xd, Xn (64-bit: reverse all 8 bytes = bswap64).
func encREV64(rd, rn int) uint32 {
	return 0xDAC00C00 | reg(rn)<<5 | reg(rd)
}

// ── bit-manipulation instruction encoders ────────────────────────────────────

// encCLZ encodes CLZ Xd, Xn (64-bit count leading zeros).
// Data Processing (1 source): sf=1, S=0, opcode2=00000, opcode=000100(4)
// 1_1_0_11010110_00000_000100_Rn_Rd = 0xDAC01000 | rn<<5 | rd
func encCLZ(rd, rn int) uint32 {
	return 0xDAC01000 | reg(rn)<<5 | reg(rd)
}

// encCLZ32 encodes CLZ Wd, Wn (32-bit count leading zeros).
// sf=0: 0x5AC01000 | rn<<5 | rd
func encCLZ32(rd, rn int) uint32 {
	return 0x5AC01000 | reg(rn)<<5 | reg(rd)
}

// encRBIT encodes RBIT Xd, Xn (64-bit reverse bits).
// opcode=000000 → 0xDAC00000 | rn<<5 | rd
func encRBIT(rd, rn int) uint32 {
	return 0xDAC00000 | reg(rn)<<5 | reg(rd)
}

// encRBIT32 encodes RBIT Wd, Wn (32-bit reverse bits).
func encRBIT32(rd, rn int) uint32 {
	return 0x5AC00000 | reg(rn)<<5 | reg(rd)
}

// encCNT8B encodes CNT V<d>.8B, V<n>.8B (count set bits per byte, 8 bytes).
// Advanced SIMD two-register misc: Q=0, U=0, size=00, opcode=00101
// 0_0_0_01110_00_10000_00101_10_Rn_Rd = 0x0E205800 | vn<<5 | vd
func encCNT8B(vd, vn int) uint32 {
	return 0x0E205800 | reg(vn)<<5 | reg(vd)
}

// encADDVb encodes ADDV Bd, V<n>.8B (across-lane add, byte).
// Advanced SIMD across lanes: Q=0, U=0, size=00, opcode=11011
// 0_0_0_01110_00_11000_11011_10_Rn_Rd = 0x0E31B800 | vn<<5 | vd
func encADDVb(vd, vn int) uint32 {
	return 0x0E31B800 | reg(vn)<<5 | reg(vd)
}

// encUMOVb0 encodes UMOV Wd, V<n>.B[0] (extract byte lane 0 to 32-bit GP reg).
// Advanced SIMD copy: Q=0, op=0, imm5=00001 (byte lane 0), imm4=0111
// Verified encoding: 0x0E013C00 | vn<<5 | rd
func encUMOVb0(rd, vn int) uint32 {
	return 0x0E013C00 | reg(vn)<<5 | reg(rd)
}

// ── 128-bit arithmetic encoders ───────────────────────────────────────────────

// encADDS encodes ADDS Xd, Xn, Xm (add, set flags — for 128-bit lo half).
func encADDS(rd, rn, rm int) uint32 {
	return 0xAB000000 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encADC encodes ADC Xd, Xn, Xm (add with carry, no flag update — for hi half).
func encADC(rd, rn, rm int) uint32 {
	return 0x9A000000 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encSUBS encodes SUBS Xd, Xn, Xm (subtract, set flags — for lo half).
func encSUBS(rd, rn, rm int) uint32 {
	return 0xEB000000 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encSBC encodes SBC Xd, Xn, Xm (subtract with carry, no flag update — for hi half).
func encSBC(rd, rn, rm int) uint32 {
	return 0xDA000000 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encUMULH encodes UMULH Xd, Xn, Xm (unsigned multiply high — hi 64 bits of 64×64).
func encUMULH(rd, rn, rm int) uint32 {
	return 0x9BC07C00 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encSMULH encodes SMULH Xd, Xn, Xm (signed multiply high — hi 64 bits of 64×64).
func encSMULH(rd, rn, rm int) uint32 {
	return 0x9B407C00 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encNEGS encodes NEGS Xd, Xm (negate and set flags): SUBS Xd, XZR, Xm.
func encNEGS(rd, rm int) uint32 {
	return 0xEB0003E0 | reg(rm)<<16 | reg(rd)
}

// encNGC encodes NGC Xd, Xm (negate with carry): SBC Xd, XZR, Xm.
func encNGC(rd, rm int) uint32 {
	return 0xDA0003E0 | reg(rm)<<16 | reg(rd)
}

// encUBFM encodes UBFM Xd, Xn, #immr, #imms (unsigned bitfield move).
// LSL Xd, Xn, #n = UBFM Xd, Xn, #(64-n), #(63-n)
// LSR Xd, Xn, #n = UBFM Xd, Xn, #n, #63
func encUBFM(rd, rn, immr, imms int) uint32 {
	return 0xD3400000 | ufield("bit position", immr, 6)<<16 | ufield("bit position", imms, 6)<<10 | reg(rn)<<5 | reg(rd)
}

// encASR encodes ASR Xd, Xn, #n (arithmetic shift right by immediate).
// ASR Xd, Xn, #n = SBFM Xd, Xn, #n, #63
func encASR(rd, rn, n int) uint32 {
	return 0x9340FC00 | ufield("shift", n, 6)<<16 | reg(rn)<<5 | reg(rd)
}

// encCCMP encodes CCMP Xn, Xm, #nzcv, cond (conditional compare registers).
// If cond is true: flags = Xn - Xm; else flags = nzcv.
func encCCMP(rn, rm, nzcv, cond int) uint32 {
	return 0xFA400000 | reg(rm)<<16 | cond4(cond)<<12 | reg(rn)<<5 | cond4(nzcv)
}

// encSBCS encodes SBCS Xd, Xn, Xm (subtract with carry, set flags).
// 1 1 1 11010 000 Rm 000000 Rn Rd → 0xFA000000 | rm<<16 | rn<<5 | rd
func encSBCS(rd, rn, rm int) uint32 {
	return 0xFA000000 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encCSEL encodes CSEL Xd, Xn, Xm, cond (conditional select, 64-bit).
// If cond is true: Xd = Xn; else Xd = Xm.
// Encoding: 1001 1010 100 Rm cond 00 Rn Rd = 0x9A800000 | rm<<16 | cond<<12 | rn<<5 | rd
func encCSEL(rd, rn, rm, cond int) uint32 {
	return 0x9A800000 | reg(rm)<<16 | cond4(cond)<<12 | reg(rn)<<5 | reg(rd)
}

// ── exclusive-access, barrier and system-register encoders ───────────────────

// encLDAXRW encodes LDAXR Wt, [Xn] (32-bit load-acquire exclusive; zero-extends).
func encLDAXRW(rt, rn int) uint32 {
	return 0x885FFC00 | reg(rn)<<5 | reg(rt)
}

// encLDAXR encodes LDAXR Xt, [Xn] (64-bit load-acquire exclusive).
func encLDAXR(rt, rn int) uint32 {
	return 0xC85FFC00 | reg(rn)<<5 | reg(rt)
}

// encSTLXRW encodes STLXR Ws, Wt, [Xn] (32-bit store-release exclusive).
// Ws receives 0 on success, 1 on failure; it must differ from Wt and Xn.
func encSTLXRW(rs, rt, rn int) uint32 {
	return 0x8800FC00 | reg(rs)<<16 | reg(rn)<<5 | reg(rt)
}

// encSTLXR encodes STLXR Ws, Xt, [Xn] (64-bit store-release exclusive).
// Ws receives 0 on success, 1 on failure; it must differ from Xt and Xn.
func encSTLXR(rs, rt, rn int) uint32 {
	return 0xC800FC00 | reg(rs)<<16 | reg(rn)<<5 | reg(rt)
}

// encDMBISH encodes DMB ISH (full data memory barrier, inner shareable).
func encDMBISH() uint32 { return 0xD5033BBF }

// encMRSTPIDR encodes MRS Xt, TPIDR_EL0 (read the thread pointer).
func encMRSTPIDR(rt int) uint32 { return 0xD53BD040 | reg(rt) }

// encMSRTPIDR encodes MSR TPIDR_EL0, Xt (write the thread pointer).
func encMSRTPIDR(rt int) uint32 { return 0xD51BD040 | reg(rt) }

// encSXTW encodes SXTW Xd, Wn (sign-extend word to 64-bit = SBFM Xd, Xn, #0, #31).
func encSXTW(rd, rn int) uint32 { return 0x93407C00 | reg(rn)<<5 | reg(rd) }

// encCMPregW encodes CMP Wn, Wm (32-bit compare; ignores the upper register halves).
func encCMPregW(rn, rm int) uint32 {
	return 0x6B00001F | reg(rm)<<16 | reg(rn)<<5
}

// encANDimmAlign encodes AND Xd|SP, Xn, #-align (round down to a multiple of
// align, a power of two greater than 1). Rd=31 targets SP. #-(1<<k) is the
// bitmask immediate N=1, immr=64-k, imms=63-k.
func encANDimmAlign(rd, rn, align int) uint32 {
	if align < 2 || align&(align-1) != 0 {
		return encFail("alignment %d is not a power of two above 1", align)
	}
	k := bits.TrailingZeros(uint(align))
	return 0x92400000 | uint32(64-k)<<16 | uint32(63-k)<<10 | reg(rn)<<5 | reg(rd)
}

func encANDimmAlign16(rd, rn int) uint32 { return encANDimmAlign(rd, rn, 16) }

// encNOP encodes NOP.
func encNOP() uint32 { return 0xD503201F }

// encSBFM encodes SBFM Xd, Xn, #immr, #imms.
func encSBFM(rd, rn, immr, imms int) uint32 {
	return 0x93400000 | ufield("bit position", immr, 6)<<16 | ufield("bit position", imms, 6)<<10 | reg(rn)<<5 | reg(rd)
}

// ── register-save, FP-environment and 32-bit forms used by musl's .s files ───

// encSTPpre encodes STP Xt1, Xt2, [Xn, #byteOff]! (pre-index).
func encSTPpre(rt1, rt2, rn, byteOff int) uint32 {
	return encSTP(rt1, rt2, rn, byteOff) | 1<<23
}

// encLDPpost encodes LDP Xt1, Xt2, [Xn], #byteOff (post-index).
func encLDPpost(rt1, rt2, rn, byteOff int) uint32 {
	return encLDP(rt1, rt2, rn, byteOff)&^(3<<23) | 1<<23
}

// encSTPD encodes STP Dt1, Dt2, [Xn, #byteOff] (signed offset, multiple of 8).
func encSTPD(rt1, rt2, rn, byteOff int) uint32 {
	return encSTP(rt1, rt2, rn, byteOff)&0x01FFFFFF | 0x6C000000
}

// encLDPD encodes LDP Dt1, Dt2, [Xn, #byteOff].
func encLDPD(rt1, rt2, rn, byteOff int) uint32 {
	return encLDP(rt1, rt2, rn, byteOff)&0x01FFFFFF | 0x6C000000
}

// encSTPW encodes STP Wt1, Wt2, [Xn, #byteOff] (signed offset, multiple of 4).
func encSTPW(rt1, rt2, rn, byteOff int) uint32 {
	return 0x29000000 | sfield("offset of a register pair", byteOff, 4, 7)<<15 | reg(rt2)<<10 | reg(rn)<<5 | reg(rt1)
}

// encLDPW encodes LDP Wt1, Wt2, [Xn, #byteOff].
func encLDPW(rt1, rt2, rn, byteOff int) uint32 {
	return encSTPW(rt1, rt2, rn, byteOff) | 1<<22
}

// System registers of the FP environment, as the op0..op2 field of MRS/MSR.
const (
	sysFPCR = 0x1A20 << 5
	sysFPSR = 0x1A21 << 5
)

// encMRS encodes MRS Xt, sysreg.
func encMRS(rt, sysreg int) uint32 { return 0xD5380000 | sysField(sysreg) | reg(rt) }

// encMSR encodes MSR sysreg, Xt.
func encMSR(sysreg, rt int) uint32 { return 0xD5180000 | sysField(sysreg) | reg(rt) }

// encMOVZW encodes MOVZ Wd, #imm16.
func encMOVZW(rd, imm16 int) uint32 {
	return 0x52800000 | ufield("immediate", imm16, 16)<<5 | reg(rd)
}

// encMOVregW encodes MOV Wd, Wm, which clears the upper half of Xd.
func encMOVregW(rd, rm int) uint32 { return encORRW(rd, regXZR, rm) }

// encANDW encodes AND Wd, Wn, Wm.
func encANDW(rd, rn, rm int) uint32 {
	return 0x0A000000 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encBICW encodes BIC Wd, Wn, Wm (Wn &^ Wm).
func encBICW(rd, rn, rm int) uint32 {
	return 0x0A200000 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encORRW encodes ORR Wd, Wn, Wm.
func encORRW(rd, rn, rm int) uint32 {
	return 0x2A000000 | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// Bitmask immediates of AND (32-bit), as the immr:imms field.
const (
	immW0x1f        = 0<<6 | 4  // 0x0000001f
	immW0xc00000    = 10<<6 | 1 // 0x00c00000
	immWnot0xc00000 = 8<<6 | 29 // 0xff3fffff
)

// encANDimmW encodes AND Wd, Wn, #imm, where imm is one of the immW constants.
func encANDimmW(rd, rn, imm int) uint32 {
	return 0x12000000 | ufield("bitmask", imm, 12)<<10 | reg(rn)<<5 | reg(rd)
}

// encCMPimmW encodes CMP Wn, #imm12.
func encCMPimmW(rn, imm12 int) uint32 {
	return 0x7100001F | ufield("immediate", imm12, 12)<<10 | reg(rn)<<5
}

// encCMNimm encodes CMN Xn, #imm12 (compare with -imm12).
func encCMNimm(rn, imm12 int) uint32 {
	return 0xB100001F | ufield("immediate", imm12, 12)<<10 | reg(rn)<<5
}

// encCSINCW encodes CSINC Wd, Wn, Wm, cond: Wn if cond holds, else Wm + 1.
func encCSINCW(rd, rn, rm, cond int) uint32 {
	return 0x1A800400 | reg(rm)<<16 | cond4(cond)<<12 | reg(rn)<<5 | reg(rd)
}

// Opcodes of the scalar FP instructions that encFP1 and encFP2 encode, in their
// single-precision form.
const (
	fpFABS   = 0x1E20C000
	fpFSQRT  = 0x1E21C000
	fpFRINTP = 0x1E24C000 // toward plus infinity
	fpFRINTM = 0x1E254000 // toward minus infinity
	fpFRINTZ = 0x1E25C000 // toward zero
	fpFRINTA = 0x1E264000 // to nearest, ties away from zero
	fpFRINTX = 0x1E274000 // current rounding mode, raises inexact
	fpFRINTI = 0x1E27C000 // current rounding mode
	fpFCVTAS = 0x9E240000 // to a signed Xd: to nearest, ties away from zero
	fpFCVTZS = 0x9E380000 // to a signed Xd: toward zero

	fpFMAXNM = 0x1E206800
	fpFMINNM = 0x1E207800
)

// encFP1 encodes op Rd, Vn, on doubles if double is set, otherwise on floats.
func encFP1(op uint32, double bool, rd, rn int) uint32 {
	return encFP2(op, double, rd, rn, 0)
}

// encFP2 encodes op Vd, Vn, Vm, on doubles if double is set, otherwise on
// floats.
func encFP2(op uint32, double bool, rd, rn, rm int) uint32 {
	if double {
		op |= 1 << 22
	}
	return op | reg(rm)<<16 | reg(rn)<<5 | reg(rd)
}

// encCBNZW encodes CBNZ Wt, #imm19*4.
func encCBNZW(rt, imm19 int) uint32 {
	return 0x35000000 | sfield("branch offset", imm19, 1, 19)<<5 | reg(rt)
}
