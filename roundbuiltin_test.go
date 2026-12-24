package main

import "testing"

// TestRoundBuiltins: the program with the output of gcc -O0. gcc's long
// double is wider than gaston's, so what it gives for one is exact there.
func TestRoundBuiltins(t *testing.T) {
	sameAsGcc(t, "testdata/roundbuiltin.c", "-lm")
}

func TestRoundBuiltinErrors(t *testing.T) {
	const direct = "must be directly called"
	checkBuiltinRows(t, []builtinRow{
		{"int f(void) { return __builtin_ifloor(); }", "'__builtin_ifloor' expects 1 args, got 0", "too few arguments"},
		{"int f(void) { return __builtin_iround(1, 2); }", "'__builtin_iround' expects 1 args, got 2", "too many arguments"},
		{"double f(void) { return __builtin_powi(1.0); }", "'__builtin_powi' expects 2 args, got 1", "too few arguments"},
		{"long f(char *p) { return __builtin_lceil(p); }", "'__builtin_lceil' arg 1", "incompatible type for argument 1"},
		{"double f(char *p) { return __builtin_powi(p, 2); }", "'__builtin_powi' arg 1", "incompatible type for argument 1"},
		{"int (*p)(double) = __builtin_ifloor;", direct, direct},
		{"int (*p)(double) = __builtin_irint;", direct, direct},
		{"double (*p)(double, int) = __builtin_powi;", direct, direct},
		// No constants: out of range, or up to the rounding mode.
		{"int g = __builtin_ifloor(1e10);", "constant", "not constant"},
		{"int g = __builtin_iceil(-4294967296.0);", "constant", "not constant"},
		{"int g = __builtin_iround(4294967295.5);", "constant", "not constant"},
		{"long g = __builtin_lfloor(0x1p64);", "constant", "not constant"},
		{"long g = __builtin_lceil(__builtin_nan(\"\"));", "constant", "not constant"},
		{"int g = __builtin_irint(3.0);", "constant", "not constant"},
		{"int g = __builtin_ifloor(2147483647.9), h = __builtin_iceil(-2147483648.9);", "", ""},
	})
}
