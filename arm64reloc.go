// arm64reloc.go — the relocation types of AArch64 (AAELF64) that gaston
// writes or applies.
package main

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

// Relocations of the loader, and those of code that only this link knows.
const (
	rAArch64Copy          = 1024
	rAArch64GlobDat       = 1025
	rAArch64JumpSlot      = 1026
	rAArch64Relative      = 1027
	rAArch64TLSTPRel64    = 1030
	rAArch64TLSDesc       = 1031
	rAArch64Ld64GotPage15 = 313 // R_AARCH64_LD64_GOTPAGE_LO15, of gcc -fpic
)

// ARM64 relocation type constants (AAELF64 spec).
const (
	rAArch64Abs64  = 257 // R_AARCH64_ABS64: absolute 64-bit (S + A)
	rAArch64Call26 = 283 // R_AARCH64_CALL26: BL target (S + A - P) >> 2
)

// Relocations of the local-exec model. Both take the offset of the symbol from
// the thread pointer (AAELF64).
const (
	rAArch64TLSLEAddHi12   = 549 // R_AARCH64_TLSLE_ADD_TPREL_HI12: bits 12 to 23
	rAArch64TLSLEAddLo12NC = 551 // R_AARCH64_TLSLE_ADD_TPREL_LO12_NC: bits 0 to 11
)
