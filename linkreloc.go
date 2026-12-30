// linkreloc.go — the relocations of code.
//
// These are the types that gaston and gcc emit for static programs (AAELF64).
// Two groups are relaxed, because a static program knows every address:
//
//   - Loads of an address from the global offset table (GOT) compute the address
//     instead, so there is no GOT. The two are the same instructions but for the
//     last: "adrp x0, page; ldr x0, [x0, slot]" becomes "adrp; add". That needs
//     the symbol within 4 GiB of the code, like all other data gcc refers to.
//   - The initial-exec model of thread-local storage, which loads the offset from
//     the thread pointer from the GOT, becomes the local-exec model, as in GNU ld.
//     So does the model of -fPIC, a call through a descriptor (TLSDESC).
//
// A third group is what neither emits but other compilers do: an absolute
// address built 16 bits at a time by MOVZ and MOVK, which is all that TinyCC
// uses for the address of an object.
package main

import "fmt"

// The names are elf.R_AARCH64's.
const (
	rAArch64Prel32           = 261 // R_AARCH64_PREL32
	rAArch64MovwUabsG0       = 263 // R_AARCH64_MOVW_UABS_G0
	rAArch64MovwUabsG0NC     = 264 // R_AARCH64_MOVW_UABS_G0_NC
	rAArch64MovwUabsG1       = 265 // R_AARCH64_MOVW_UABS_G1
	rAArch64MovwUabsG1NC     = 266 // R_AARCH64_MOVW_UABS_G1_NC
	rAArch64MovwUabsG2       = 267 // R_AARCH64_MOVW_UABS_G2
	rAArch64MovwUabsG2NC     = 268 // R_AARCH64_MOVW_UABS_G2_NC
	rAArch64MovwUabsG3       = 269 // R_AARCH64_MOVW_UABS_G3
	rAArch64AdrPrelPgHi21    = 275 // R_AARCH64_ADR_PREL_PG_HI21
	rAArch64AdrPrelPgHi21NC  = 276 // R_AARCH64_ADR_PREL_PG_HI21_NC
	rAArch64AddAbsLo12NC     = 277 // R_AARCH64_ADD_ABS_LO12_NC
	rAArch64Ldst8AbsLo12NC   = 278 // R_AARCH64_LDST8_ABS_LO12_NC
	rAArch64LdPrelLo19       = 273 // R_AARCH64_LD_PREL_LO19
	rAArch64AdrPrelLo21      = 274 // R_AARCH64_ADR_PREL_LO21
	rAArch64TstBr14          = 279 // R_AARCH64_TSTBR14
	rAArch64CondBr19         = 280 // R_AARCH64_CONDBR19
	rAArch64Jump26           = 282 // R_AARCH64_JUMP26
	rAArch64Ldst16AbsLo12NC  = 284 // R_AARCH64_LDST16_ABS_LO12_NC
	rAArch64Ldst32AbsLo12NC  = 285 // R_AARCH64_LDST32_ABS_LO12_NC
	rAArch64Ldst64AbsLo12NC  = 286 // R_AARCH64_LDST64_ABS_LO12_NC
	rAArch64Ldst128AbsLo12NC = 299 // R_AARCH64_LDST128_ABS_LO12_NC
	rAArch64AdrGotPage       = 311 // R_AARCH64_ADR_GOT_PAGE
	rAArch64Ld64GotLo12NC    = 312 // R_AARCH64_LD64_GOT_LO12_NC
	rAArch64TLSIEAdrPage21   = 541 // R_AARCH64_TLSIE_ADR_GOTTPREL_PAGE21
	rAArch64TLSIELd64Lo12NC  = 542 // R_AARCH64_TLSIE_LD64_GOTTPREL_LO12_NC
	rAArch64TLSDescAdrPage21 = 562 // R_AARCH64_TLSDESC_ADR_PAGE21
	rAArch64TLSDescLd64Lo12  = 563 // R_AARCH64_TLSDESC_LD64_LO12_NC
	rAArch64TLSDescAddLo12   = 564 // R_AARCH64_TLSDESC_ADD_LO12_NC
	rAArch64TLSDescCall      = 569 // R_AARCH64_TLSDESC_CALL
)

// The two relocations of an access to a thread-local variable through its
// descriptor (emitThreadAddrTLV). ELF has no such thing, so these are numbers
// that no relocation of AArch64 has: they are in the object that the writer
// lays out for macOS, and macho.go writes them as ARM64_RELOC_TLVP_LOAD_PAGE21
// and ARM64_RELOC_TLVP_LOAD_PAGEOFF12. A relocation of ELF's own descriptors,
// which only assembly for Linux can ask for, stays an error there.
const (
	rThreadVarPage21    = 0x10000 + 8
	rThreadVarPageOff12 = 0x10000 + 9
)

// The relocations that only assembly for macOS asks for (asmmacho.go) are
// numbers of the same kind: machRel(type, n) is the relocation of Mach-O of
// that type on 1<<n bytes. A difference of two symbols is two of them at one
// place, ARM64_RELOC_SUBTRACTOR with the symbol that is taken away and then
// ARM64_RELOC_UNSIGNED with the other. With rMachLocal the relocation names a
// place in a section and no symbol.
const (
	rMachO     = 0x20000
	rMachLocal = 0x1000
)

func machRel(typ uint8, log2 int) uint32 { return rMachO | uint32(log2)<<8 | uint32(typ) }

// isTPRel reports whether a relocation wants the distance of its symbol from
// the thread pointer.
func isTPRel(rtype uint32) bool {
	switch rtype {
	case rAArch64TLSLEAddHi12, rAArch64TLSLEAddLo12NC, rAArch64TLSIEAdrPage21, rAArch64TLSIELd64Lo12NC:
		return true
	}
	return isTLSDesc(rtype)
}

// isTLSDesc reports whether a relocation belongs to a call through a
// descriptor.
func isTLSDesc(rtype uint32) bool {
	switch rtype {
	case rAArch64TLSDescAdrPage21, rAArch64TLSDescLd64Lo12, rAArch64TLSDescAddLo12, rAArch64TLSDescCall:
		return true
	}
	return false
}

// isMovwUabs reports whether a relocation puts 16 bits of an absolute address
// into a MOVZ or a MOVK.
func isMovwUabs(rtype uint32) bool {
	return rtype >= rAArch64MovwUabsG0 && rtype <= rAArch64MovwUabsG3
}

// isInsnReloc reports whether relocInsn applies relocations of a type.
func isInsnReloc(rtype uint32) bool {
	switch rtype {
	case rAArch64AdrPrelPgHi21, rAArch64AdrPrelPgHi21NC, rAArch64AddAbsLo12NC,
		rAArch64Ldst8AbsLo12NC, rAArch64Ldst16AbsLo12NC, rAArch64Ldst32AbsLo12NC,
		rAArch64Ldst64AbsLo12NC, rAArch64Ldst128AbsLo12NC,
		rAArch64TstBr14, rAArch64CondBr19, rAArch64Jump26, rAArch64Call26, rAArch64LdPrelLo19, rAArch64AdrPrelLo21,
		rAArch64AdrGotPage, rAArch64Ld64GotLo12NC:
		return true
	}
	return isMovwUabs(rtype) || isTPRel(rtype)
}

// relocInsn applies a relocation to the instruction insn at the address place.
// target is S + A, the address that the relocation refers to, or its distance
// from the thread pointer if isTPRel.
func relocInsn(insn, rtype uint32, place, target uint64) (uint32, error) {
	// expect guards the relaxations, which replace the whole instruction.
	expect := func(mask, op uint32, what string) error {
		if insn&mask != op {
			return fmt.Errorf("%s relocates the instruction %#08x, which is no %s", relocName(rtype), insn, what)
		}
		return nil
	}
	// branch puts the distance to target into a field of the given width.
	branch := func(width, shift int) (uint32, error) {
		d := int64(target - place)
		if d%4 != 0 {
			return 0, fmt.Errorf("the target of a branch is not aligned (%#x)", target)
		}
		if limit := int64(1) << (width + 1); d < -limit || d >= limit {
			return 0, fmt.Errorf("a branch is out of range (%d bytes)", d)
		}
		mask := uint32(1)<<width - 1
		return insn&^(mask<<shift) | uint32(d>>2)&mask<<shift, nil
	}
	lo12 := func(scale int) (uint32, error) {
		if target&(1<<scale-1) != 0 {
			return 0, fmt.Errorf("the address %#x of a %d-byte access is not aligned", target, 1<<scale)
		}
		return insn&^(0xfff<<10) | uint32(target&0xfff)>>scale<<10, nil
	}

	if isMovwUabs(rtype) {
		if err := expect(0x5f800000, 0x52800000, "MOVZ or MOVK"); err != nil {
			return 0, err
		}
		// The types come in pairs for the 16 bits of group 0 to 3: the first of
		// a pair is for the instruction that sets the highest bits, and has
		// nothing above its group to lose. Group 3 needs no such check.
		group := (rtype - rAArch64MovwUabsG0) / 2
		checked := (rtype-rAArch64MovwUabsG0)%2 == 0 && group < 3
		if checked && target>>(16*(group+1)) != 0 {
			return 0, fmt.Errorf("the address %#x does not fit in the %d bits of %s", target, 16*(group+1), relocName(rtype))
		}
		return insn&^(0xffff<<5) | uint32(target>>(16*group)&0xffff)<<5, nil
	}

	switch rtype {
	case rAArch64Call26, rAArch64Jump26:
		return branch(26, 0)
	case rAArch64CondBr19:
		return branch(19, 5)
	case rAArch64TstBr14:
		return branch(14, 5)
	case rAArch64LdPrelLo19:
		return branch(19, 5)
	case rAArch64AdrPrelLo21:
		if err := expect(0x9f000000, 0x10000000, "ADR"); err != nil {
			return 0, err
		}
		d := int64(target - place)
		if d < -1<<20 || d >= 1<<20 {
			return 0, fmt.Errorf("an address is out of range of ADR (%d bytes)", d)
		}
		return insn&0x9f00001f | uint32(d)&3<<29 | uint32(d>>2)&0x7ffff<<5, nil

	case rAArch64AdrPrelPgHi21, rAArch64AdrPrelPgHi21NC, rAArch64AdrGotPage:
		if err := expect(0x9f000000, 0x90000000, "ADRP"); err != nil {
			return 0, err
		}
		pages := int64(target&^0xfff-place&^0xfff) >> 12
		if (pages < -1<<20 || pages >= 1<<20) && rtype != rAArch64AdrPrelPgHi21NC {
			return 0, fmt.Errorf("the address %#x is out of range of %#x (4 GiB)", target, place)
		}
		p := uint32(pages)
		return insn&0x9f00001f | p&3<<29 | p>>2&0x7ffff<<5, nil

	case rAArch64AddAbsLo12NC, rAArch64Ldst8AbsLo12NC:
		return lo12(0)
	case rAArch64Ldst16AbsLo12NC:
		return lo12(1)
	case rAArch64Ldst32AbsLo12NC:
		return lo12(2)
	case rAArch64Ldst64AbsLo12NC:
		return lo12(3)
	case rAArch64Ldst128AbsLo12NC:
		return lo12(4)
	case rAArch64Ld64GotLo12NC:
		if err := expect(0xffc00000, 0xf9400000, "64-bit load"); err != nil {
			return 0, err
		}
		insn = 0x91000000 | insn&0x3ff // ADD Xt, Xn, #lo12
		return lo12(0)

	case rAArch64TLSLEAddHi12, rAArch64TLSLEAddLo12NC:
		return patchTPRel(insn, rtype, target)
	case rAArch64TLSIEAdrPage21, rAArch64TLSDescAdrPage21:
		if err := expect(0x9f000000, 0x90000000, "ADRP"); err != nil {
			return 0, err
		}
		if target >= 1<<32 {
			return 0, fmt.Errorf("offset %d from the thread pointer is out of range", target)
		}
		return 0xd2a00000 | uint32(target>>16)<<5 | insn&31, nil // MOVZ Xd, #hi16, LSL #16
	case rAArch64TLSIELd64Lo12NC:
		if err := expect(0xffc00000, 0xf9400000, "64-bit load"); err != nil {
			return 0, err
		}
		if insn&31 != insn>>5&31 {
			// MOVK completes the register that the MOVZ set.
			return 0, fmt.Errorf("%s loads into X%d from X%d, not the same register", relocName(rtype), insn&31, insn>>5&31)
		}
		return 0xf2800000 | uint32(target&0xffff)<<5 | insn&31, nil // MOVK Xd, #lo16

	// Of the call through a descriptor the first two instructions become the
	// MOVZ and MOVK of X0, where the function returns the offset.
	case rAArch64TLSDescLd64Lo12:
		if err := expect(0xffc00000, 0xf9400000, "64-bit load"); err != nil {
			return 0, err
		}
		return 0xf2800000 | uint32(target&0xffff)<<5 | insn>>5&31, nil
	case rAArch64TLSDescAddLo12, rAArch64TLSDescCall:
		return encNOP(), nil
	}
	return 0, fmt.Errorf("unsupported relocation type %s", relocName(rtype))
}
