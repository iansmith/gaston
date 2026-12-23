package main

import "testing"

// constraints_test.go: constraint violations that gaston used to accept. Each
// test is a table for checkSeverities, which GASTON_CHECK_GCC=1 compares with
// gcc; the declarations of compatDecls are in scope.

// TestArraySizeIsInteger: C11 6.7.6.2p1.
func TestArraySizeIsInteger(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "int x[i]; int y[(char)i]; int z[i][i + 1]; typedef int T[i]; T w; l = sizeof(int[i]) + sizeof x;", false},
		{always, "int x[1.5];", false},
		{always, "int x[d];", false},
		{always, "int x[ip];", false},
		{always, "int x[2][d];", false},
		{always, "typedef int T[d];", false},
		{always, "l = sizeof(int[d]);", false},
		{always, "int x[1.5];", true},
	})
}

// TestSizeofBitField: C11 6.5.3.4p1.
func TestSizeofBitField(t *testing.T) {
	const bits = "struct { int a : 3, b; } x, *p = &x; "
	checkSeverities(t, []sevTest{
		{ok, bits + "l = sizeof x.b + sizeof(p->a + 1) + sizeof(0, p->a) + sizeof(+x.a) + sizeof(x.a = 1) + __alignof__(x.b);", false},
		{always, bits + "l = sizeof x.a;", false},
		{always, bits + "l = sizeof(p->a);", false},
		{always, bits + "l = __alignof__(x.a);", false},
	})
}
