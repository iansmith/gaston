package main

import "testing"

// TestComplexBuiltins: the complex builtins without a header are what gcc 13
// makes of them at -O0. builtins_lib.c is the library they call; gcc wrote the
// .want from the same two sources (mkwant.sh).
func TestComplexBuiltins(t *testing.T) {
	checkGccProgram(t, "testdata/complex/builtins.want",
		"testdata/complex/io.c", "testdata/complex/builtins_lib.c", "testdata/complex/builtins.c")
}

// TestComplexBuiltinErrors: gcc 13 has an error for each of these, too.
func TestComplexBuiltinErrors(t *testing.T) {
	checkRejected(t, []rejectedProgram{
		{"double _Complex f(void) { return __builtin_conj(); }", "'__builtin_conj' expects 1 arg, got 0"},
		{"double _Complex z; double _Complex f(void) { return __builtin_conj(z, z); }", "'__builtin_conj' expects 1 arg, got 2"},
		{"int *p; double _Complex f(void) { return __builtin_conj(p); }", "'__builtin_conj' arg 1: a pointer used where a complex value was expected"},
		{"struct s { int a; } v; double f(void) { return __builtin_creal(v); }", "'__builtin_creal' arg 1: a struct or union used where a complex value was expected"},
		{"double _Complex z; void f(void) { __builtin_creal(z) = 1; }", "lvalue required"},
		{"double _Complex z; double *f(void) { return &__builtin_cimag(z); }", "lvalue required"},
		{"int *p; double f(void) { return __builtin_cabs(p); }", "arg 1: a pointer used where a complex value was expected"},
		{"double f(void) { return __builtin_cabs(); }", "expects 1 args, got 0"},
		{"double _Complex z; double f(void) { return __builtin_carg(z, z); }", "'__builtin_carg' expects 1 args, got 2"},
		{"int *p; double f(void) { return __builtin_carg(p); }", "'__builtin_carg' arg 1: a pointer used where a complex value was expected"},
		{"double _Complex z; double _Complex f(void) { return __builtin_cpow(z); }", "expects 2 args, got 1"},
	})
}

// complexBuiltinTypes: the type of a call is that of the function, whatever
// the argument is, and creal of a const object is not const.
const complexBuiltinTypes = "double _Complex z; const float _Complex cz;\n" +
	"#define A(n, e, T) int a##n[_Generic(e, T: 1, default: -1)]\n" +
	"A(1, __builtin_conjf(z), float _Complex); A(2, __builtin_cimagl(z), long double); A(3, __builtin_cabsf(z), float);\n" +
	"A(4, __builtin_carg(z), double); A(5, __builtin_cargf(z), float); A(6, __builtin_cexpl(z), long double _Complex);\n" +
	"A(7, __builtin_creal(cz), double); A(8, __builtin_crealf(cz), float); A(9, __builtin_conj(cz), double _Complex);\n" +
	"A(10, __builtin_cabsl(1), long double); A(11, __builtin_cargl(z), long double); A(12, __builtin_cpowl(z, cz), long double _Complex);\n" +
	"A(13, __builtin_creall(cz), long double); A(14, __builtin_conjl(1.0f), long double _Complex);\n" +
	// A constant, as gcc has it.
	"static double sr = __builtin_creal(3.0 + 4.0i); static float _Complex sc = __builtin_conjf(1); enum { E = (int)__builtin_cimag(7.5i) };\n" +
	// A declaration of the program for a name that a builtin is not a call of.
	"double conj(int); double f(void) { return __builtin_conj(z) == z; }\n" +
	"double cabs(double _Complex); double g(void) { return __builtin_cabs(z) + cabs(z); }\n"

func TestComplexBuiltinTypes(t *testing.T) {
	checkAccepted(t, []string{complexBuiltinTypes})
}

// TestComplexBuiltinTypesLongDouble64: under -mlong-double-64 the l forms
// still have long double in their types, which is not double. So have fabsl
// and fmaxl, whose results were double.
func TestComplexBuiltinTypesLongDouble64(t *testing.T) {
	defer func(old bool) { useLongDouble64 = old }(useLongDouble64)
	useLongDouble64 = true
	checkAccepted(t, []string{
		complexBuiltinTypes,
		"long double x; int a[_Generic(__builtin_fabsl(x), long double: 1, default: -1)]; int b[_Generic(__builtin_fmaxl(x, x), long double: 1, default: -1)];",
	})
}
