package main

import "testing"

// TestScalarLiteralConstant: a compound literal of a scalar type is an
// lvalue and no constant expression (C11 6.6). GNU C puts its value in its
// place where it is a whole initializer of a static object, and in a
// brace-enclosed list converts it too; gaston read it everywhere, also as an
// array bound and as an operand.
func TestScalarLiteralConstant(t *testing.T) {
	checkSeverities(t, []sevTest{
		{always, "_Static_assert((int){3} == 3, \"\");", true},
		{always, "enum { XA = (int){3} };", true},
		{always, "enum { XA = !(int){3} };", true},
		{always, "int xa[(int){3}];", true},
		{always, "struct xs { int a[(int){3}]; };", true},
		{always, "struct xs { int a : (int){3}; };", true},
		{always, "int xa[] = {[(int){3}] = 1};", true},
		{always, "_Alignas((int){16}) int x;", true},
		{always, "int x __attribute__((aligned((int){16})));", true},
		{always, "switch (i) { case (int){3}: ; }", false},
		{always, "static int xa[(int){3}];", false},
		{always, "int xa[(int){3}] = {1};", false},
		{always, "i = __builtin_choose_expr((int){1}, 2, 3);", false},
		{ok, "int xa[(int){3}]; (void)xa;", false},
		{ok, "enum { XA = sizeof((int){3}) }; int xa[sizeof((char[5]){0})];", true},

		{always, "int x = (int){3} + 1;", true},
		{always, "int x = !(int){3};", true},
		{always, "int x = (char)(int){3};", true},
		{always, "int x = (int){3} ? 1 : 2;", true},
		{always, "int *x = (int *){&i} + 1;", true},
		{always, "long x = (int){3};", true},
		{always, "unsigned x = (int){3};", true},
		{always, "double x = (int){3};", true},
		{always, "_Bool x = (int){3};", true},
		{always, "void *x = (int *){0};", true},
		{always, "static long x = (int){3};", false},
		{always, "int xa[] = {(int){3} + 1};", true},
		{always, "int xa[] = {1 ? (int){3} : 2};", true},
		{always, "int x = (int){i};", true},

		{ifPedantic, "int x = (int){3};", true},
		{ifPedantic, "int x = 1 ? (int){3} : 2;", true},
		{ifPedantic, "unsigned x = (enum e){E1};", true},
		{ifPedantic, "int *x = (int *){&i};", true},
		{ifPedantic, "static int x = (int){3};", false},
		{ifPedantic, "int x = {(long){3}};", true},
		{ifPedantic, "double xa[] = {(int){3}, (char){1}};", true},
		{ifPedantic, "const char *xa[] = {(char *){\"abc\"}};", true},
		{ifPedantic, "struct { int a : 3; _Bool b; } x = {(long){3}, (int){3}};", true},
		{ifPedantic, "int x = (int){(long){3}};", true},
	})
	checkGccProgram(t, "testdata/literal_scalar.want", "testdata/literal_scalar.c")
}
