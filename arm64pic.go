// arm64pic.go — the A64 sequences for the address of a symbol that another
// module may define and of a thread-local one, with their relocations. Which
// sequence a symbol gets is decided in pic.go.
package main

// codeReloc is a relocation of the instruction at words behind the first one of
// a sequence.
type codeReloc struct {
	at    int
	rtype uint32
}

// relocs are those of the ADRP and of the ADD, or LDR from the GOT, behind it.
func (ref addrRef) relocs() []codeReloc {
	if ref.got {
		return []codeReloc{{0, rAArch64AdrGotPage}, {1, rAArch64Ld64GotLo12NC}}
	}
	return []codeReloc{{0, rAArch64AdrPrelPgHi21}, {1, rAArch64AddAbsLo12NC}}
}

func (ref tlsRef) relocs() []codeReloc {
	switch ref.model {
	case tlsVariable:
		return []codeReloc{{0, rThreadVarPage21}, {1, rThreadVarPageOff12}}
	case tlsGlobalDynamic:
		return []codeReloc{{0, rAArch64TLSDescAdrPage21}, {1, rAArch64TLSDescLd64Lo12}, {2, rAArch64TLSDescAddLo12}, {3, rAArch64TLSDescCall}}
	case tlsInitialExec:
		return []codeReloc{{0, rAArch64TLSIEAdrPage21}, {1, rAArch64TLSIELd64Lo12NC}}
	}
	return []codeReloc{{0, rAArch64TLSLEAddHi12}, {1, rAArch64TLSLEAddLo12NC}}
}

// emitGOTAddr sets rd to the address of a symbol, from the GOT.
func (cb *codeBuilder) emitGOTAddr(rd int, kind addrKind, name string) {
	if kind == addrOfGlobal {
		cb.addrUsed[name] = true
	}
	cb.addrRefs = append(cb.addrRefs, addrRef{at: len(cb.instrs), kind: kind, name: name, got: true})
	cb.emit(encADRP(rd, 0))
	cb.emit(encLDRuoff(rd, rd, 0))
}

// emitCallNoPLT calls a function through the GOT if that is wanted, and reports
// whether it did.
func (cb *codeBuilder) emitCallNoPLT(name string) bool {
	if !cb.refs.callsByGOT(name) {
		return false
	}
	cb.emitGOTAddr(regX16, addrOfFunc, name)
	cb.emit(encBLR(regX16))
	return true
}

// encSTRpre encodes STR Xt, [Xn, #imm]!.
func encSTRpre(rt, rn, imm int) uint32 {
	return 0xF8000C00 | sfield("pre-index offset", imm, 1, 9)<<12 | reg(rn)<<5 | reg(rt)
}

// emitThreadAddrGD sets X9 to the address of the thread's copy of a symbol by
// way of its descriptor: the function there is called with the address of the
// descriptor in X0 and returns the distance from the thread pointer. It
// changes nothing but X0, the link register and the flags, and X0 may hold an
// argument or an operand here. The first four instructions are in the order
// that the ABI has for them, so that a linker can replace them.
func (cb *codeBuilder) emitThreadAddrGD(name string) {
	cb.emit(encSTRpre(regX0, regSP, -16))
	cb.tlsRefs = append(cb.tlsRefs, tlsRef{len(cb.instrs), name, tlsGlobalDynamic})
	cb.emit(encADRP(regX0, 0))
	cb.emit(encLDRuoff(regX9, regX0, 0))
	cb.emit(encADDimm(regX0, regX0, 0))
	cb.emit(encBLR(regX9))
	cb.emit(encMRSTPIDR(regX9))
	cb.emit(encADDreg(regX9, regX9, regX0))
	cb.emit(encLDRpost(regX0, regSP, 16))
}

// emitThreadAddrIE does it by the offset that the GOT holds. It uses X17.
func (cb *codeBuilder) emitThreadAddrIE(name string) {
	cb.emit(encMRSTPIDR(regX17))
	cb.tlsRefs = append(cb.tlsRefs, tlsRef{len(cb.instrs), name, tlsInitialExec})
	cb.emit(encADRP(regX9, 0))
	cb.emit(encLDRuoff(regX9, regX9, 0))
	cb.emit(encADDreg(regX9, regX9, regX17))
}

// tlsRef is a use of a thread-local object: the words at and at+1 are ADDs to
// be filled in with its offset from the thread pointer.
type tlsRef struct {
	at    int
	sym   string
	model tlsModel // of another model than local-exec: see pic.go
}

// emitThreadAddr sets X9 to the address of the calling thread's copy of name.
func (cb *codeBuilder) emitThreadAddr(name string) {
	cb.addrUsed[name] = true
	switch cb.refs.threadModel(name) {
	case tlsVariable:
		cb.emitThreadAddrTLV(name)
		return
	case tlsGlobalDynamic:
		cb.emitThreadAddrGD(name)
		return
	case tlsInitialExec:
		cb.emitThreadAddrIE(name)
		return
	}
	cb.emit(encMRSTPIDR(regX9))
	cb.tlsRefs = append(cb.tlsRefs, tlsRef{len(cb.instrs), name, tlsLocalExec})
	cb.emit(encADDimmLSL12(regX9, regX9, 0))
	cb.emit(encADDimm(regX9, regX9, 0))
}

// emitThreadAddrTLV is the access of macOS, which has no distance from a
// thread pointer. A thread-local variable there has a descriptor of three
// words (macho.go writes it), and the first is the address of a function of
// the system that returns the address of the calling thread's copy when it is
// called with the address of the descriptor in X0. The descriptor is reached
// through a word that the linker makes, as an address in the GOT is.
//
// The function keeps every register but X0, X16, X17 and the link register:
// clang holds values in all the others across the call, the vector registers
// in full, so the system is bound to it. X0 may hold an argument or an operand
// here and is kept on the stack; the result is in X9 like that of the other
// models.
func (cb *codeBuilder) emitThreadAddrTLV(name string) {
	cb.emit(encSTRpre(regX0, regSP, -16))
	cb.tlsRefs = append(cb.tlsRefs, tlsRef{len(cb.instrs), name, tlsVariable})
	cb.emit(encADRP(regX0, 0))
	cb.emit(encLDRuoff(regX0, regX0, 0))
	cb.emit(encLDRuoff(regX9, regX0, 0))
	cb.emit(encBLR(regX9))
	cb.emit(encMOVreg(regX9, regX0))
	cb.emit(encLDRpost(regX0, regSP, 16))
}
