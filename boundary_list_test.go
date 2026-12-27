package main

// boundary_list_test.go: what still crosses the line that boundary_test.go
// watches. Lower the numbers and take out what you mend; add nothing.

// laneExceptions are what is left for the lane that is to mend it, by file, with
// the number of times where that is not one:
//
//	name, Type.method, Type.field   declared by an arm64 file
//	muslsrc.X                       what internal/muslsrc says of the machine
//	"word"                          the name of the machine in a string
//	asm:"text"                      A64 code in a string, blanks as "_"
//	insn:N, reloc:N                 an instruction or a relocation as a number
//	asks:expression                 a comparison that asks which target there is
//	policy:T, sets:V                in an arm64 file: a type of the linker's
//	                                policy, a variable of a neutral file
type laneExceptions struct {
	lane, reason string
	uses         map[string]string
}

var boundaryExceptions = []laneExceptions{
	{"ASM", "the assembler still keeps an instruction as an asmInst of the tables, and applies its relocations as words", map[string]string{
		"asmdirective.go": `"armv8"*11 "armv9"*6 asmInst asmInst.name*4 asmInst.ops*4 asmOpnd asmOpnd.expr*2 asmOpnd.hasImm
			asmOpnd.kind*8 asmOpnd.name*4 asmOpnd.pos*4 asmOpnd.wide*2 asmScanner.instruction asmScanner.register*3
			asmTable elf.R_AARCH64_TLSDESC_ADD elf.R_AARCH64_TLSDESC_CALL elf.R_AARCH64_TLSDESC_LDR opndFP*3 opndImm
			opndLiteral opndReg*3`,
		"asmdriver.go": `"AARCH64" "__ARM_"*5`,
		"asmfile.go": `asmInst*2 asmInst.name*2 asmInst.pending asmInst.pos*3 asmInst.resolve asmTable elf.R_AARCH64 encNOP
			encodeAsm*2 relocInsn*2`,
		"asmmacro.go": `asmScanner.register`,
	}},
	{"CODE", "the object writer still works on the words and the tables of elfGen, not on a codeResult", map[string]string{
		"asmgoto.go":   `codeBuilder codeBuilder.labels`,
		"nestedgen.go": `cacheNames`,
		"objgen.go": `addrOfFunc addrOfString addrRef.at addrRef.kind*2 addrRef.name*5 addrRef.relocs codeBuilder*3
			codeBuilder.addrRefs codeBuilder.addrUsed*2 codeBuilder.applyFixups*2 codeBuilder.externBLs*3
			codeBuilder.funcEnds codeBuilder.instrs*4 codeBuilder.labels*10 codeBuilder.refs*2 codeBuilder.tlsRefs
			codeLabel*2 codeReloc.at*2 codeReloc.rtype*2 elfGen elfGen.asms elfGen.cb*3 elfGen.funcRetType
			elfGen.genFunc*2 elfGen.globalKind elfGen.isObjMode elfGen.localFuncs*3 elfGen.pendingParams*3
			elfGen.structDefs elfGen.unit externBLRecord externBLRecord.at externBLRecord.sym*8 funcLabel*4
			newCodeBuilder*2 paramArg rAArch64Abs64*2 rAArch64Call26 tlsRef.at tlsRef.relocs tlsRef.sym`,
	}},
	{"LINK", "the linker still merges words, adds its routines to a codeBuilder and rewrites instructions itself", map[string]string{
		"arm64runtime.go":    `policy:dynLinker`,
		"arm64targetlink.go": `policy:dynLinker`,
		"dynlink.go": `codeBuilder codeBuilder.instrs*3 codeBuilder.labels dynLinker.emitStart emitLSELibInit encMOVZ encNOP*3
			isTPRel isUndefRef ldsoPrims lseFlagName lseFlagWanted muslEntry*4 muslPrim*3 muslPrim.emit*2
			muslPrim.name*8 muslPrim.refs*2 muslPrim.symbols*2 muslPrims muslStartC rAArch64Abs64*2
			rAArch64AddAbsLo12NC rAArch64AdrGotPage*3 rAArch64AdrPrelPgHi21*3 rAArch64AdrPrelPgHi21NC
			rAArch64Call26*2 rAArch64CondBr19 rAArch64Jump26*2 rAArch64Ld64GotLo12NC*2 rAArch64Ld64GotPage15
			rAArch64Ldst64AbsLo12NC*3 rAArch64Prel32 rAArch64TLSDescAddLo12 rAArch64TLSDescAdrPage21
			rAArch64TLSDescLd64Lo12 rAArch64TLSIEAdrPage21 rAArch64TLSIELd64Lo12NC rAArch64TLSLEAddHi12
			rAArch64TLSLEAddLo12NC rAArch64TstBr14 relocInsn selectCachePrims selectLSEPrims selectPrimsOf
			selectQuadPrims`,
		"dynout.go": `a53Off*2 codeBuilder.applyFixups codeBuilder.defineLabel*2 codeBuilder.instrs*23 codeBuilder.labels*4
			codeBuilder.resolveAddrs encNOP*2 erratumSites fixErratum843419 insn:0x6ffffff9 insn:0x6ffffffb
			lseFlagName*3 muslEntry*3 muslPrim.aliases muslPrim.emit muslPrim.name muslPrim.refs newCodeBuilder
			pltEntryCode pltEntrySize pltHeader pltHeaderCode rAArch64AddAbsLo12NC rAArch64AdrPrelPgHi21
			rAArch64Ldst64AbsLo12NC relocInsn veneerWords`,
		"initfini.go": `isUndefRef`,
		"linker.go": `a53Off*2 codeBuilder codeBuilder.applyFixups codeBuilder.defineLabel*3 codeBuilder.instrs*20
			codeBuilder.labels*12 codeBuilder.resolveAddrs elf.R_AARCH64 emitMuslPrims emitPicolibcRuntime encNOP*2
			erratumSites fixErratum843419 isTPRel*2 isUndefRef*2 lseFlagName*5 lseFlagWanted muslEntry*3 muslPrim
			muslPrim.aliases muslPrim.emit*2 muslPrim.name*3 muslPrim.refs*2 muslStartC rAArch64Abs64*3
			rAArch64Call26 rAArch64CondBr19 rAArch64Jump26 rAArch64Prel32 rAArch64TstBr14 relocInsn selectCachePrims
			selectFenvPrims selectLSEPrims selectMuslPrims*2 selectQuadPrims veneerWords withLSEInit`,
		"linkflags.go": `muslEntry`,
		"linkmap.go":   `isUndefRef muslEntry`,
	}},
	{"FRONT", "headers, predefined macros and the names of options and attributes are still those of one machine", map[string]string{
		"attrs.go":            `"aarch64"`,
		"flags.go":            `"armv8"*10 "armv9"*4 options.machineArch`,
		"mathflags.go":        `"__ARM_"*2`,
		"muslsrc/muslsrc.go":  `"aarch64"*18`,
		"pragmacpp.go":        `"aarch64"`,
		"preproc.go":          `"AARCH64" "AArch64" "__ARM_"*11 "aarch64"*2 armACLEHeader armBF16Header armFP16Header armNeonHeader`,
		"transparentunion.go": `abiType abiTypeOf`,
		"vector.go":           `neonType`,
	}},
	{"none", "it stays: help for people, which names the targets", map[string]string{
		"build.go": `"arm64"`,
		"main.go":  `"aarch64"`,
	}},
}

// pendingHooks are the hooks that no neutral file calls yet, for the lane that
// is to call them. target_test.go tries those that work already.
var pendingHooks = map[string]string{
	"ASM":   "asmArch.directives asmArch.instruction asmInsn.encode asmInsn.pending asmInsn.resolve asmInsn.sizes",
	"CODE":  "codeArch.genCode",
	"FRONT": "frontArch.headers",
	"LINK":  "linkArch.apply linkArch.canApply linkArch.repair linkArch.room linkArch.routines linkRoutine.code pltShape.write",
}
