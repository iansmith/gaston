package main

import (
	"fmt"
	"testing"
)

// TestMathFold: which calls of the math functions are constants, for gcc 13:
// those whose value sets no errno and is finite. testdata/c23/mathfold.c has
// the values. gaston refused every one of them.
func TestMathFold(t *testing.T) {
	const lib = "double sqrt(double); long double sinl(long double); "
	checkForms(t, []struct{ src, want string }{
		{"double d = __builtin_sqrt(2) + __builtin_pow(2, 0.5);", "...."},
		{"float d[] = { __builtin_sinf(1), __builtin_atan2f(1, 2), __builtin_fmodf(7, 4) };", "...."},
		{"long double d = __builtin_expl(1) + __builtin_floorl(2.5L);", "...."},
		{"int f(int c) { static long n = __builtin_lround(2.5); switch (c) { case (int)__builtin_sqrt(16): return n; } return 0; }", "...."},
		{"enum { E = __builtin_sqrt(4.0) == 2 };", "...."},
		{"double d = __builtin_log(1);", "...."},

		// The names of the library are the same functions (what -pedantic says
		// of them is below), unless they are the program's own.
		{lib + "double d = sqrt(4.0);", "...."},
		{lib + "struct { long double v[2]; } d = { { sinl(1), 2 * sinl(2) } };", "...."},
		{"static double sqrt(double x) { return x; } double d = sqrt(4.0);", "EEEE"},
		{"double foo(double); double d = foo(4.0);", "EEEE"},

		// Domain and range errors, and what depends on the rounding mode.
		{"double d = __builtin_sqrt(-1);", "EEEE"},
		{"double d = __builtin_log(0);", "EEEE"},
		{"double d = __builtin_acos(1.5);", "EEEE"},
		{"double d = __builtin_exp(800);", "EEEE"},
		{"double d = __builtin_pow(0, -1);", "EEEE"},
		{"double d = __builtin_fmod(1, 0);", "EEEE"},
		{"float d = __builtin_expf(100);", "EEEE"},
		{"double d = __builtin_ldexp(1, 5000);", "EEEE"},
		{"long d = __builtin_lround(1e30);", "EEEE"},
		{"double d = __builtin_rint(1);", "EEEE"},
		{"double x; double d = __builtin_sqrt(x);", "EEEE"},
	})

	files := map[string]string{}
	var rows []saidRow
	for i, src := range []string{
		"double d = sqrt(4.0);",
		"struct { int i; double d; } s = { 1, 1 + sqrt(4.0) };",
		"double f(void) { static double d = sqrt(4.0); return d; }",
	} {
		name := fmt.Sprintf("m%d.c", i)
		files[name] = "double sqrt(double);\n" + src + "\n"
		want := []string{"2: initializer element is not a constant expression"}
		rows = append(rows, saidRow{name, "-std=gnu17", nil, false}, saidRow{name, "-std=gnu17 -pedantic", want, false},
			saidRow{name, "-std=c2x -pedantic-errors", want, true})
	}
	checkSaid(t, tree(t, files), rows, "near initialization")
}
