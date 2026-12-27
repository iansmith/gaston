package main

// boundary_list_test.go: what still crosses the line that boundary_test.go
// watches. Take out what you mend; add nothing.

// laneExceptions are what the neutral files still use of arm64's, for the lane
// that is to mend it: names (a method with its type, a field with a dot), and in
// quotes words of string literals.
type laneExceptions struct {
	lane, reason string
	uses         map[string]string
}

var boundaryExceptions = []laneExceptions{
	{"ASM", "the assembler still keeps an instruction as an asmInst of the tables, and applies its relocations as words", map[string]string{
		"asmdirective.go": `"armv8" "armv9" asmTable elf.R_AARCH64_TLSDESC_ADD elf.R_AARCH64_TLSDESC_CALL
			elf.R_AARCH64_TLSDESC_LDR`,
		"asmdriver.go": `"AARCH64" "__ARM_"`,
		"asmfile.go":   `asmTable elf.R_AARCH64 elf.R_AARCH64_TLSDESC_CALL encNOP encodeAsm relocInsn`,
		"asmparse.go":  `asmFormLabel asmFormName asmFormSet asmOperandAt asmOperandForms asmRelocOperators`,
	}},
	{"CODE", "the object writer still works on the words and the tables of elfGen, not on a codeResult", map[string]string{
		"asmgoto.go":   `.labels codeBuilder`,
		"asmstmt.go":   `platformReg regFP vecRegister`,
		"nestedgen.go": `cacheNames`,
		"objgen.go": `.addrRefs .addrUsed .asms .at .cb .externBLs .funcEnds .funcRetType .globalKind .instrs .isObjMode
			.kind .labels .localFuncs .name .pendingParams .refs .rtype .structDefs .sym .tlsRefs .unit
			addrOfFunc addrOfString addrRef.relocs codeBuilder codeBuilder.applyFixups codeLabel elfGen
			elfGen.genFunc externBLRecord funcLabel newCodeBuilder paramArg rAArch64Abs64 rAArch64Call26
			tlsRef.relocs`,
	}},
	{"LINK", "the linker still merges words, adds its routines to a codeBuilder and rewrites instructions itself", map[string]string{
		"driver.go": `a53Fix`,
		"dynlink.go": `.emit .instrs .labels .name .refs codeBuilder dynLinker.emitStart emitLSELibInit encMOVZ encNOP
			isInsnReloc isTPRel isUndefRef ldsoPrims lseFlagName lseFlagWanted muslEntry muslPrim
			muslPrim.symbols muslPrims muslStartC rAArch64Abs64 rAArch64AddAbsLo12NC rAArch64AdrGotPage
			rAArch64AdrPrelPgHi21 rAArch64AdrPrelPgHi21NC rAArch64Call26 rAArch64CondBr19 rAArch64Jump26
			rAArch64Ld64GotLo12NC rAArch64Ld64GotPage15 rAArch64Ldst64AbsLo12NC rAArch64Prel32
			rAArch64TLSDescAddLo12 rAArch64TLSDescAdrPage21 rAArch64TLSDescLd64Lo12 rAArch64TLSIEAdrPage21
			rAArch64TLSIELd64Lo12NC rAArch64TLSLEAddHi12 rAArch64TLSLEAddLo12NC rAArch64TstBr14 relocInsn
			selectCachePrims selectLSEPrims selectPrimsOf selectQuadPrims`,
		"dynout.go": `.aliases .emit .instrs .labels .name .refs a53Off codeBuilder.applyFixups codeBuilder.defineLabel
			codeBuilder.resolveAddrs encNOP erratumSites fixErratum843419 lseFlagName muslEntry newCodeBuilder
			pltEntryCode pltEntrySize pltHeader pltHeaderCode rAArch64AddAbsLo12NC rAArch64AdrPrelPgHi21
			rAArch64Ldst64AbsLo12NC relocInsn veneerWords`,
		"initfini.go": `isUndefRef`,
		"linker.go": `.aliases .emit .instrs .labels .name .refs a53Fix a53Off codeBuilder codeBuilder.applyFixups
			codeBuilder.defineLabel codeBuilder.resolveAddrs elf.R_AARCH64 emitMuslPrims emitPicolibcRuntime
			encNOP erratumSites fixErratum843419 isInsnReloc isTPRel isUndefRef lseFlagName lseFlagWanted
			muslEntry muslPrim muslStartC rAArch64Abs64 rAArch64Call26 rAArch64CondBr19 rAArch64Jump26
			rAArch64Prel32 rAArch64TstBr14 relocInsn sbrkGlobalName selectCachePrims selectFenvPrims
			selectLSEPrims selectMuslPrims selectQuadPrims veneerWords withLSEInit`,
		"linkflags.go": `a53FixNames muslEntry`,
		"linkmap.go":   `isUndefRef muslEntry`,
		"main.go":      `options.linkA53Fix`,
	}},
	{"FRONT", "the features of the target are a part of the C types, the lexer and the preprocessor", map[string]string{
		"ast.go":       `armTarget`,
		"attrs.go":     `"aarch64" armTarget lexer.declaredTarget targetArgs`,
		"excess.go":    `armTarget.with targetOf`,
		"flags.go":     `"armv8" "armv9" options.machineArch`,
		"irgen.go":     `armTarget targetOf`,
		"lexer.go":     `armTarget lexer.targetPragma`,
		"mathflags.go": `"__ARM_"`,
		"pragmacpp.go": `"aarch64"`,
		"preproc.go": `"AARCH64" "AArch64" "__ARM_" "aarch64" armACLEHeader armBF16Header armFP16Header armNeonHeader
			armTarget commandTarget preprocessor.pragmaTarget targetState`,
		"transparentunion.go": `abiType abiTypeOf`,
		"vector.go":           `neonType`,
	}},
	{"none", "help for people, which names the targets; it stays", map[string]string{
		"build.go": `"arm64"`,
		"main.go":  `"aarch64"`,
	}},
}

// pendingHooks are the hooks that no neutral file calls yet, for the lane that
// is to call them. target_test.go tries those that work already.
// pltShape.write is another one, for LINK.
var pendingHooks = map[string]string{
	"ASM":   "asmArch.directives asmArch.instruction asmInsn.encode asmInsn.pending asmInsn.resolve asmInsn.sizes",
	"CODE":  "codeArch.genCode",
	"FRONT": "frontArch.headers",
	"LINK":  "linkArch.apply linkArch.canApply linkArch.repair linkArch.room linkArch.routines",
}
