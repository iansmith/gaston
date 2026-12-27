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
//	insn:N, reloc:N                 an instruction or a relocation as a number,
//	                                or the bytes of one
//	asks:expression                 a comparison that asks which target there is
//	policy:T, sets:V                in an arm64 file: a type of the linker's
//	                                policy, a variable of a neutral file
type laneExceptions struct {
	lane, reason string
	uses         map[string]string
}

var boundaryExceptions = []laneExceptions{
	{"none", "it stays: help for people, which names the targets", map[string]string{
		"build.go": `"arm64"`,
		"main.go":  `"aarch64"`,
	}},
	{"none", "it stays: the file of this package that has musl's sources for the machine, as an arm64 file has it elsewhere", map[string]string{
		"muslsrc/aarch64.go": `"aarch64"*20`,
	}},
	{"LINK", "the name of the flag of the routines, for which linkRoutine.flag is there", map[string]string{
		"linkroutine.go": `"__gaston_init_lse_atomics"`,
	}},
	{"FRONT", "names that all targets share have arm64's word: the prefix of the tags of the machine's vector types, and the slot of the result", map[string]string{
		"vector.go": `"neon"`,
		"irgen.go":  `"__x8_"`,
	}},
}

// pendingHooks are the hooks that no neutral file calls yet, for the lane that
// is to call them. target_test.go tries those that work already.
var pendingHooks = map[string]string{}
