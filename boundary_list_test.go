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
	{"ASM", "the macros that a source for the assembler gets besides those of C: no hook has them, and the contract has to have one", map[string]string{
		"asmdriver.go": `"AARCH64" "__ARM_"*5`,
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
	"FRONT": "frontArch.headers",
}
