package main

import (
	"os"
	"path/filepath"
	"strings"
)

// The programs of tcc's tests/tests2 that tcc's own Makefile runs on arm64 and
// that do not need "tcc -run" (60 and 96, which a static tcc cannot do). Those
// in tccExits end with that status, as their .expect files say.
const tccSelfTests = "00_assignment 01_comment 02_printf 03_struct 04_for 05_array 06_case 07_function 08_while " +
	"09_do_while 10_pointer 11_precedence 12_hashdefine 13_integer_literals 14_if 15_recursion 16_nesting 17_enum " +
	"18_include 19_pointer_arithmetic 20_pointer_comparison 21_char_array 22_floating_point 23_type_coercion " +
	"24_math_library 25_quicksort 26_character_constants 27_sizeof 28_strings 29_array_address 30_hanoi 31_args " +
	"32_led 33_ternary_op 35_sizeof 36_array_initialisers 37_sprintf 38_multiple_array_index 39_typedef 40_stdio " +
	"41_hashif 42_function_pointer 43_void_param 44_scoped_declarations 45_empty_for 46_grep 47_switch_return " +
	"48_nested_break 49_bracket_evaluation 50_logical_second_arg 51_static 52_unnamed_enum 54_goto 55_lshift_type " +
	"64_macro_nesting 67_macro_concat 70_floating_point_literals 71_macro_empty_arg 72_long_long_constant 73_arm64 " +
	"75_array_in_struct_init 76_dollars_in_identifiers 77_push_pop_macro 78_vla_label 79_vla_continue 80_flexarray " +
	"81_types 82_attribs_position 83_utf8_in_identifiers 84_hex-float 86_memory-model 87_dead_code 88_codeopt " +
	"89_nocode_wanted 90_struct-init 91_ptr_longlong_arith32 92_enum_bitfield 93_integer_promotion 94_generic " +
	"95_bitfields 95_bitfields_ms 97_utf8_string_literal"

var tccExits = map[string]bool{"77_push_pop_macro": true, "84_hex-float": true, "86_memory-model": true}

// The tests with long double constants.
var tccLongDouble = map[string]bool{"70_floating_point_literals": true, "73_arm64": true}

// tccSelf is TinyCC compiling itself. The tcc that each compiler built (stage
// 1) compiles tcc.c and the one file of tcc's runtime that arm64 needs; each
// build links those objects with its own linker and musl into a second tcc
// (stage 2), which compiles tcc.c again and the programs of tests2; those are
// linked the same way and run. Every object file must be the same in both
// builds, and every program must print the same.
//
// The linking is the harness's, not tcc's: tcc 0.9.27 does not know the
// relocations of the musl that gcc built (R_AARCH64_LDST64_ABS_LO12_NC).
func tccSelf() program {
	p := tccSources("tcc-self")
	self := func(obj string) []string {
		return tccArgs("-Isrc", "-DONE_SOURCE=1", "-DTCC_TARGET_ARM64", "-c", "src/tcc.c", "-o", obj)
	}
	p.steps = []step{
		run("tcc", self("tcc2.o")...),
		run("tcc", tccArgs("-c", "src/lib/lib-arm64.c", "-o", "lib-arm64.o")...),
		linked("tcc2", "tcc2.o", "lib-arm64.o"),
		run("tcc2", "-v"),
		run("tcc2", self("tcc3.o")...),
	}
	p.outputs = []string{"tcc2.o", "lib-arm64.o", "tcc3.o"}
	return tccTests(p, "tcc2", true)
}

// tccTests2 is the part of tccSelf that a tcc whose own long double is not
// the 16 bytes of its target can do (gaston's was not before -musl had
// binary128): the stage 1 tcc of each build compiles the
// programs of tests2 that have no long double constant, and they are linked
// and run.
func tccTests2() program {
	p := tccSources("tcc-tests2")
	p.steps = []step{run("tcc", tccArgs("-c", "src/lib/lib-arm64.c", "-o", "lib-arm64.o")...)}
	p.outputs = []string{"lib-arm64.o"}
	return tccTests(p, "tcc", false)
}

// tccSources is the tcc entry with tcc's own sources in the work directory,
// under src.
func tccSources(name string) program {
	p := tcc()
	p.name = name
	inner := p.setup
	p.setup = func(src, workloads, work string) error {
		if err := inner(src, workloads, work); err != nil {
			return err
		}
		for _, pattern := range []string{"*.c", "*.h", "*.def"} {
			if err := copyFiles(filepath.Join(src, pattern), filepath.Join(work, "src")); err != nil {
				return err
			}
		}
		if err := copyFiles(filepath.Join(src, "lib", "lib-arm64.c"), filepath.Join(work, "src", "lib")); err != nil {
			return err
		}
		config, err := os.ReadFile(filepath.Join(workloads, "tcc-config.h"))
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(work, "src", "config.h"), config, 0o644)
	}
	return p
}

// tccTests adds the steps that compile the programs of tests2 with the binary
// cc, link each with lib-arm64.o and run it.
func tccTests(p program, cc string, longDouble bool) program {
	for _, test := range strings.Fields(tccSelfTests) {
		if tccLongDouble[test] && !longDouble {
			continue
		}
		var flags, args []string
		switch test {
		case "76_dollars_in_identifiers":
			flags = []string{"-fdollars-in-identifiers"}
		case "31_args":
			args = []string{"arg1", "arg2", "arg3", "arg4", "arg5"}
		case "46_grep":
			args = []string{`[^* ]*[:a:d: ]+\:\*-/: $`, "46_grep.c"}
		}
		program := run(test, args...)
		if tccExits[test] {
			program = program.failing()
		}
		p.steps = append(p.steps,
			run(cc, tccArgs(append(flags, "-c", test+".c", "-o", test+".o")...)...),
			linked(test, test+".o", "lib-arm64.o"), program)
		p.outputs = append(p.outputs, test+".o")
	}
	return p
}
