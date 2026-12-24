package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// binaryCompilers are gaston and, if asked for, gcc.
func binaryCompilers(t *testing.T) []string {
	if checkGcc() {
		return []string{driverBin(t), "gcc"}
	}
	return []string{driverBin(t)}
}

// TestBinaryConstantErrors: what begins like a binary constant and is none is
// an error with gcc 13's words, in the program and in #if, and has no other
// word from a pedantic compiler.
func TestBinaryConstantErrors(t *testing.T) {
	const form = "binary constants are"
	for _, tt := range []struct {
		number, want string
		ifOnly       bool // in the program it is a syntax error still
	}{
		{number: "0b102", want: `invalid digit "2" in binary constant`},
		{number: "0B139", want: `invalid digit "9" in binary constant`}, // the largest
		{number: "0b12.5", want: `invalid digit "5" in binary constant`},
		{number: "0b1.1", want: `invalid prefix "0b" for floating constant`},
		{number: "0b1.", want: `invalid prefix "0b" for floating constant`},
		{number: "0b1e2", want: `invalid prefix "0b" for floating constant`},
		{number: "0B1E+2", want: `invalid prefix "0b" for floating constant`},
		{number: "0b1uu", want: `invalid suffix "uu" on integer constant`},
		{number: "0b1lul", want: `invalid suffix "lul" on integer constant`},
		{number: "0b1p2", want: `invalid suffix "p2" on integer constant`, ifOnly: true},
		{number: "0b2", want: `invalid suffix "b2" on integer constant`, ifOnly: true},
		{number: "0b", want: `invalid suffix "b" on integer constant`, ifOnly: true},
	} {
		sources := []string{"#if " + tt.number + "\n#endif\nint x;"}
		if !tt.ifOnly {
			sources = append(sources, "int x = "+tt.number+";")
		}
		for _, src := range sources {
			for _, cc := range binaryCompilers(t) {
				got, said := gnuCompile(t, cc, src, []string{"-pedantic"})
				if got != 'E' || !strings.Contains(said, tt.want) || strings.Contains(said, form) {
					t.Errorf("%s: %s\n\tgot %c, want an error with %q only: %s", filepath.Base(cc), src, got, tt.want, said)
				}
				if strings.Count(said, "\n") > 4 {
					t.Errorf("%s: %s\n\tmore than its error: %s", filepath.Base(cc), src, said)
				}
			}
		}
	}
}

// TestBinaryConstantOptions: the word on a binary constant is the
// preprocessor's, which has no -W name of its own: -pedantic-errors makes it
// an error whatever -Wno-error=pedantic says, and -Werror=pedantic does not.
func TestBinaryConstantOptions(t *testing.T) {
	for _, tt := range []struct {
		opts string
		want byte
	}{
		{"-Wpedantic", 'w'},
		{"-std=c11 -pedantic", 'w'},
		{"-std=gnu2x -pedantic", '.'},
		{"-pedantic-errors -Wno-error=pedantic", 'E'},
		{"-Wno-pedantic -pedantic-errors", 'E'},
		{"-pedantic -Wno-pedantic", '.'},
		{"-pedantic -w", '.'},
		{"-pedantic -Werror", 'E'},
		{"-pedantic -Werror=pedantic", 'w'},
		{"-Werror=pedantic", 'w'},
	} {
		for _, src := range []string{"int a = 0b1;", "#if 0b1\n#endif\nint a;"} {
			for _, cc := range binaryCompilers(t) {
				if got, said := gnuCompile(t, cc, src, strings.Fields(tt.opts)); got != tt.want {
					t.Errorf("%s %s: %s\n\tgot %c, want %c: %s", filepath.Base(cc), tt.opts, src, got, tt.want, said)
				}
			}
		}
	}
}

// TestBinaryConstantPlace: a binary constant that a macro makes is reported
// where its digits are, once for each use of the macro, and one that is an
// argument where the argument is.
func TestBinaryConstantPlace(t *testing.T) {
	const src = "#define BITS 0b11\n#define F(x) x\n\nint a = BITS;\nint b = F(BITS);\nint c = F(0b1);\n"
	want := []string{
		"1: binary constants are a C2X feature or GCC extension",
		"1: binary constants are a C2X feature or GCC extension",
		"6: binary constants are a C2X feature or GCC extension",
	}
	dir := tree(t, map[string]string{"t.c": src})
	for _, cc := range binaryCompilers(t) {
		_, said := inlineSaid(t, dir, cc, "t.c", "-pedantic")
		got := slices.DeleteFunc(said, func(line string) bool { return strings.Contains(line, ": note: ") })
		if !slices.Equal(got, want) {
			t.Errorf("%s:\n\tgot  %q\n\twant %q", filepath.Base(cc), got, want)
		}
	}
}
