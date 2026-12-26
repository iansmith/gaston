package main

// ldsoprims.go: the routines that musl's shared library, which is its loader,
// has in assembly beyond those of muslprims.go. A static program has no use for
// them, so the linker supplies them to the library alone (dynlink.go).

// ldsoPrims has the same form as muslPrims.
var ldsoPrims = []muslPrim{
	// The entry point of the loader (arch/aarch64/crt_arch.h): the address of
	// the stack, which begins with argc, and that of the dynamic section, which
	// is not relocated yet.
	{name: ldsoEntry, refs: []string{"_dlstart_c"}, emit: func(cb *codeBuilder) {
		cb.emit(encMOVZ(regFP, 0, 0))
		cb.emit(encMOVZ(regLR, 0, 0))
		cb.emit(encADDimm(regX0, regSP, 0))
		cb.emitAddr(regX1, addrOfGlobal, "_DYNAMIC")
		cb.emit(encANDimmAlign16(regSP, regX0))
		cb.emitB("_dlstart_c")
	}},
	// _Noreturn void __crtjmp(void *pc, void *sp): CRTJMP of reloc.h, which
	// leaves the loader for the program.
	{name: "__crtjmp", emit: func(cb *codeBuilder) {
		cb.emit(encADDimm(regSP, regX1, 0))
		cb.emit(encBR(regX0))
	}},
	// void *dlsym(void *handle, const char *name): __dlsym also gets the
	// address of the caller, whose library RTLD_NEXT is about (dlsym.s).
	{name: "dlsym", refs: []string{"__dlsym"}, emit: func(cb *codeBuilder) {
		cb.emit(encMOVreg(regX2, regLR))
		cb.emitB("__dlsym")
	}},
	// The functions of thread-local descriptors (tlsdesc.s): X0 is the address
	// of the descriptor, the result is the distance from the thread pointer,
	// and no other register may change.
	{name: "__tlsdesc_static", emit: func(cb *codeBuilder) {
		cb.emit(encLDRuoff(regX0, regX0, 8))
		cb.emit(encRET())
	}},
	{name: "__tlsdesc_dynamic", emit: func(cb *codeBuilder) {
		cb.emit(encSTPpre(regX1, regX2, regSP, -16))
		cb.emit(encMRSTPIDR(regX1))
		cb.emit(encLDRuoff(regX0, regX0, 8))    // the module and the offset in it
		cb.emit(encLDP(regX0, regX2, regX0, 0)) //
		cb.emit(encSUBreg(regX2, regX2, regX1)) // the offset less the thread pointer
		cb.emit(0xf85f8000 | regX1<<5 | regX1)  // ldur x1, [x1, #-8]: the thread's table
		cb.emit(0xf8607800 | regX1<<5 | regX1)  // ldr x1, [x1, x0, lsl #3]: its copy
		cb.emit(encADDreg(regX0, regX1, regX2)) //
		cb.emit(encLDPpost(regX1, regX2, regSP, 16))
		cb.emit(encRET())
	}},
}
