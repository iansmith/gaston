package main

import (
	"io"
	"os"
	"testing"
)

// TestComplexPartErrors: what gcc 13 says of each is in the comment; a store
// into a const object is an error here where gcc only warns.
func TestComplexPartErrors(t *testing.T) {
	const ro = "of read-only location"
	const notConst = "initializer must be a constant"
	checkRejected(t, []rejectedProgram{
		// warning: assignment of read-only location '__real__ z'
		{"void f(void) { const double _Complex z = 1; __real__ z = 2; }", "assignment " + ro},
		{"const double _Complex z; void f(void) { __imag__ z += 2; }", "assignment " + ro},
		{"const _Complex int z; void f(void) { __imag__ z *= 2; }", "assignment " + ro},
		{"const double _Complex z; void f(void) { (__real__ z)++; }", "increment " + ro},
		{"const double _Complex z; void f(void) { --__imag__ z; }", "decrement " + ro},
		{"const double _Complex z; void f(void) { *&__real__ z = 1; }", "assignment " + ro},
		{"struct s { const double _Complex z; } v; void f(void) { __real__ v.z = 1; }", "assignment " + ro},
		{"const struct s { double _Complex z; } v; void f(void) { __real__ v.z = 1; }", "assignment " + ro},
		{"struct s { double _Complex z; }; void f(const struct s *p) { __imag__ p->z = 1; }", "assignment " + ro},
		{"const double _Complex za[2]; void f(void) { __imag__ za[1] = 1; }", "assignment " + ro},
		{"void f(const double _Complex *p) { __real__ *p = 1; }", "assignment " + ro},
		// error: initializer element is not constant
		{"double _Complex z; static double *p = &__imag__ z;", notConst},
		{"double _Complex z; static double *p = &__real__ z;", notConst},
		{"double _Complex za[2]; double *p = &__imag__ za[1];", notConst},
		{"struct s { double _Complex z; } v; double *p = &__real__ v.z;", notConst},
		{"double _Complex z; void f(void) { static double *p = &__real__ z; }", notConst},
		{"double _Complex z; long n = (long)&__real__ z;", notConst},
		{"double _Complex z; double *p = &*&__real__ z;", notConst},
		{"_Complex int z; int *p = &__imag__ z;", notConst},
		// error: field name not in record or union initializer; array index in
		// non-array initializer
		{"double _Complex z = {.x = 1};", "designator in the initializer of a scalar"},
		{"double _Complex z = {[0] = 1};", "designator in the initializer of a scalar"},
		// An element that initializes nothing is checked all the same.
		{"int x = {1, undeclared};", "undefined variable 'undeclared'"},
		{"int *p; void f(void) { double _Complex z = {1, p * p}; }", "invalid operands"},
	})
}

// TestComplexPartAccepted: gcc 13 accepts these without a word, except where
// the comment says what it warns.
func TestComplexPartAccepted(t *testing.T) {
	const pick = "int a[_Generic(P, T *: 1, const T *: -1, volatile T *: -1, const volatile T *: -1)];\n"
	checkAccepted(t, []string{
		"const float _Complex z;\n#define P &__imag__ z\n#define T float\n" + pick,
		"volatile double _Complex z;\n#define P &__real__ z\n#define T double\n" + pick,
		"const volatile _Complex int z;\n#define P &__imag__ z\n#define T int\n" + pick,
		"struct s { const double _Complex z; } v;\n#define P &__real__ v.z\n#define T double\n" + pick,
		"const volatile double _Complex z; __typeof__(__real__ z) x; void f(void) { x = 1; }",
		"const double _Complex z; __typeof__(__imag__ z) x; void f(void) { x = 1; }",
		"volatile double _Complex z; void f(void) { __real__ z = 1; double *p = &__real__ z; }",
		"const double _Complex z; void f(void) { __builtin_memcpy(&__real__ z, &__imag__ z, 8); }",
		"const double _Complex za[3]; void f(const double *); void g(void) { f(&__real__ za[1]); double *q = &__imag__ za[2]; }",
		"double _Complex z; double *p = (double *)&z + 1;",
		"double _Complex z; void f(void) { double *p = &__imag__ z; }",
		"double _Complex z; int n = sizeof(&__imag__ z);",
		// warning: excess elements in scalar initializer
		"void g(void); void f(void) { int x = {1, g()}; }",
		"double _Complex z = {1.0, {2.0, 3.0}};",
	})
}

// TestExcessScalarInitWarns: gcc 13's warning for each element after the first
// in the braces of a scalar, and none for the address of a part of a const
// complex object given to a pointer to the plain type.
func TestExcessScalarInitWarns(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = w
	got := compileError(t, "int x = { 1, 2 };\n"+
		"double _Complex z = { 1.0, 2.0, 3.0 };\n"+
		"const double _Complex cz;\n"+
		"double *f(void) { double *p = &__real__ cz; return p; }\n")
	os.Stderr = stderr
	w.Close()
	warnings, _ := io.ReadAll(r)
	want := "test.c:1: warning: excess elements in scalar initializer\n" +
		"test.c:2: warning: excess elements in scalar initializer\n" +
		"test.c:2: warning: excess elements in scalar initializer\n"
	if got != "" || string(warnings) != want {
		t.Errorf("error %q, warnings %q, want %q", got, warnings, want)
	}
}
