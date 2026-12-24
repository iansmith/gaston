package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// numberErrors are what begins as a constant and is none, with gcc 13's word
// on each.
var numberErrors = []struct{ number, want string }{
	{"0q", `invalid suffix "q" on integer constant`},
	{"12abc", `invalid suffix "abc" on integer constant`},
	{"1_000", `invalid suffix "_000" on integer constant`},
	{"1uz", `invalid suffix "uz" on integer constant`},
	{"1uu", `invalid suffix "uu" on integer constant`},
	{"1ij", `invalid suffix "ij" on integer constant`},
	{"0o7", `invalid suffix "o7" on integer constant`},
	{"0x", `invalid suffix "x" on integer constant`},
	{"0xg", `invalid suffix "xg" on integer constant`},
	{"0x1g", `invalid suffix "g" on integer constant`},
	{"0b", `invalid suffix "b" on integer constant`},
	{"0b2", `invalid suffix "b2" on integer constant`},
	{"0b1q", `invalid suffix "q" on integer constant`},
	{"0b1p2", `invalid suffix "p2" on integer constant`},
	// a sign after "e" or "p" belongs to the number
	{"0x1e+1", `invalid suffix "+1" on integer constant`},
	{"0xE-1", `invalid suffix "-1" on integer constant`},
	{"08", `invalid digit "8" in octal constant`},
	{"0192", `invalid digit "9" in octal constant`},
	{"1.0x", `invalid suffix "x" on floating constant`},
	{"1.0fl", `invalid suffix "fl" on floating constant`},
	{"1.lf", `invalid suffix "lf" on floating constant`},
	{".5q0", `invalid suffix "q0" on floating constant`},
	{"1e2e3", `invalid suffix "e3" on floating constant`},
	{"1.0f8", `invalid suffix "f8" on floating constant`},
	{"1.0w", `unsupported non-standard suffix on floating constant`},
	{"1.2.3", `too many decimal points in number`},
	{"1..2", `too many decimal points in number`},
	{"1e", `exponent has no digits`},
	{"1e+", `exponent has no digits`},
	{"1.5e+q", `exponent has no digits`},
	{"0x1p", `exponent has no digits`},
	{"0x1.p-", `exponent has no digits`},
	{"0x1.2", `hexadecimal floating constants require an exponent`},
	{"0x.8", `hexadecimal floating constants require an exponent`},
	{"0x.p1", `no digits in hexadecimal floating constant`},
}

// TestNumberErrors: such a number is one error, gcc 13's, and no syntax
// error behind it.
func TestNumberErrors(t *testing.T) {
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, tt := range numberErrors {
		dir := tree(t, map[string]string{"t.c": "int f(void) { return sizeof(" + tt.number + "); }\nint g(void) { return 1; }\n"})
		for _, cc := range compilers {
			r := runIn(t, dir, cc, "-c", "-o", os.DevNull, "t.c")
			if r.status == 0 || !strings.Contains(r.stderr, tt.want) {
				t.Errorf("%s: %s\n\tstatus %d, want %q:\n%s", filepath.Base(cc), tt.number, r.status, tt.want, r.stderr)
			}
			if cc != "gcc" && strings.Count(r.stderr, "t.c:") != 1 {
				t.Errorf("%s: %s\n\tmore than its error:\n%s", filepath.Base(cc), tt.number, r.stderr)
			}
		}
	}
}

// TestNumberSuffixes: the constants near those are constants still, and a
// macro's number does not take the next token for its suffix.
func TestNumberSuffixes(t *testing.T) {
	const src = `#define A 0x1e
#define ID(x) x
#define PLUS +
_Static_assert(A+1 == 31 && ID(0x1e)+1 == 31 && ID(0x1e)PLUS 1 == 31, "a macro's number");
_Static_assert(0x1e +1 == 31 && 0x1e + 1 == 31 && 0x1E - 1 == 29, "with a space");
_Static_assert(0xep+1 == 28 && 0x1p-2 == 0.25 && 0x.8p1 == 1 && 0X8.P1 == 16, "hexadecimal floating");
_Static_assert(1e+1 == 10 && 1.e2 == 100 && .5e-1 < 1 && 1E5f > 1 && 1.f == 1 && 1.L == 1, "floating");
_Static_assert(077u == 63 && 0x1ll == 1 && 0XAbCuLL == 2748 && 0 == 00 && 0u == 0x0, "integer");
_Static_assert(sizeof(1.f) == 4 && sizeof(1.) == 8 && sizeof(1.l) == 16 && sizeof(1LL) == 8, "types");
double _Complex z = 1.0fi + 1i + 2.j;
`
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	dir := tree(t, map[string]string{"t.c": src})
	for _, cc := range compilers {
		if r := runIn(t, dir, cc, "-c", "-o", os.DevNull, "t.c"); r.status != 0 || r.stderr != "" {
			t.Errorf("%s: status %d:\n%s", filepath.Base(cc), r.status, r.stderr)
		}
	}
}

// TestNumberSuffixesOfGCC: the suffixes that gcc 13 has for types that gaston
// lacks are named as such, and are no invalid suffix.
func TestNumberSuffixesOfGCC(t *testing.T) {
	for _, number := range []string{"1.0f16", "1.0f32", "1.0F64", "1.0f128", "1.0f32x", "1.0F64x", "1.0q", "0x1p2Q", "1.0df", "1.0dd", "1.0DL"} {
		dir := tree(t, map[string]string{"t.c": "int f(void) { return sizeof(" + number + "); }\n"})
		r := runIn(t, dir, driverBin(t), "-c", "-o", os.DevNull, "t.c")
		if r.status == 0 || !strings.Contains(r.stderr, "which GCC has, is not supported") || strings.Count(r.stderr, "t.c:") != 1 {
			t.Errorf("%s: status %d:\n%s", number, r.status, r.stderr)
		}
		if checkGcc() {
			if r := runIn(t, dir, "gcc", "-c", "-o", os.DevNull, "t.c"); r.status != 0 {
				t.Errorf("gcc: %s: status %d:\n%s", number, r.status, r.stderr)
			}
		}
	}
}
