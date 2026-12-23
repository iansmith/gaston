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

// TestMemberOperators: C11 6.5.2.3p1-2.
func TestMemberOperators(t *testing.T) {
	const decls = "struct s x, y[2], g(void), *h(void); "
	checkSeverities(t, []sevTest{
		{ok, decls + "i = x.a + sp->a + y->a + y[1].a + g().a + h()->a + (*h()).a + (&x)->a + (*sp).a;", false},
		{always, decls + "i = sp.a;", false},
		{always, decls + "i = x->a;", false},
		{always, decls + "i = y.a;", false},
		{always, decls + "i = g()->a;", false},
		{always, decls + "i = h().a;", false},
		{always, decls + "i = i.a;", false},
		{always, decls + "i = i->a;", false},
		{always, decls + "i = ipp->a;", false},
	})
}

// TestCastTypes: a cast names a scalar type or void (C11 6.5.4p2).
func TestCastTypes(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "(void)i; i = (int)l; ip = (int *)a3; fp = (F *)f0; ap3 = (A3 *)ip; i = ((F *)f0)(1); (void)(I)d;", false},
		{always, "(int[3])ip;", false},
		{always, "(A3)a3;", false},
		{always, "(int[])ip;", false},
		{always, "(int(void))f0;", false},
		{always, "(F)f1;", false},
	})
}
