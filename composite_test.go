package main

import "testing"

// TestCompositeTypes: the result of "?:" between pointers, and an object or
// function declared more than once, have the composite of the types that were
// given: a bound or a parameter list that one of them knows, at any depth, and
// for "?:" the qualifiers of both.
func TestCompositeTypes(t *testing.T) {
	const cond = "extern int (*ua)[]; extern int (*na)[3]; extern const int (*uk)[]; extern volatile int (*nv)[3]; int cc; "
	checkSeverities(t, []sevTest{
		{ok, cond + "_Static_assert(sizeof *(cc ? ua : na) == 12 && sizeof *(cc ? na : ua) == 12, \"\");", true},
		{ifPedantic, cond + "_Static_assert(sizeof *(cc ? uk : na) == 12 && sizeof *(cc ? na : uk) == 12, \"\");", true},
		{ifPedantic, cond + "int ii(void) { return sizeof *(ua ?: na); }", true},
		{always, cond + "int ii(void) { return sizeof *(cc ? ua : ua); }", true},
		{always, cond + "int ii(void) { return sizeof *(cc ? ua : 0); }", true},
		{always, cond + "void gg(void) { (*(cc ? uk : na))[0] = 1; }", true},
		{always, cond + "void gg(void) { (*(cc ? na : uk))[0] = 1; }", true},
		{always, cond + "void gg(void) { (*(cc ? nv : uk))[0] = 1; }", true},
		{ifPedantic, cond + "void gg(void) { (*(cc ? nv : ua))[0] = 1; }", true},
		{ok, "extern int (*(*xp)[])[3]; extern int (*(*xq)[2])[]; int cc;" +
			"_Static_assert(sizeof *(cc ? xp : xq) == 16 && sizeof *(*(cc ? xp : xq))[0] == 12, \"\");", true},
		{ok, "void gg(int n, int (*xa)[n], int (*xb)[4], int cc) { _Static_assert(sizeof *(cc ? xa : xb) == 16 && sizeof *(cc ? xb : xa) == 16, \"\"); }", true},
		{ok, "void gg(int n, int (*xa)[n], int (*xb)[], int cc) { int ii = sizeof *(cc ? xa : xb) + sizeof *(cc ? xb : xa); (void)ii; }", true},
		{always, "int (*xp)(), (*xq)(int); int cc; void gg(void) { (cc ? xp : xq)(1, 2); }", true},
		{always, "int (*xp)(), (*xq)(int); int cc; void gg(void) { (cc ? xq : xp)(1, 2); }", true},
		// Declared more than once.
		{ok, "extern int (*xp)[]; extern int (*xp)[3]; _Static_assert(sizeof *xp == 12, \"\");", true},
		{ok, "extern int (*xp)[3]; extern int (*xp)[]; _Static_assert(sizeof *xp == 12, \"\");", true},
		{ok, "extern int xp[][3]; extern int xp[2][3]; extern int xp[][3]; _Static_assert(sizeof xp == 24, \"\");", true},
		{ok, "extern int xa[]; int xa[] = {1, 2}; extern int xa[]; _Static_assert(sizeof xa == 8, \"\");", true},
		{ok, "extern int xa[3]; int xa[] = {1, 2}; _Static_assert(sizeof xa == 12, \"\");", true},
		{ok, "extern int (*gg(void))[]; extern int (*gg(void))[3]; _Static_assert(sizeof *gg() == 12, \"\");", true},
		{ok, "extern int (*gg(void))[3]; extern int (*gg(void))[]; _Static_assert(sizeof *gg() == 12, \"\");", true},
		{ok, "extern int (*gg(void))[3]; extern int (*gg(void))[]; int (*gg(void))[] { return 0; } _Static_assert(sizeof *gg() == 12, \"\");", true},
		{ok, "extern int (*(*xp)(int (*)[]))[]; extern int (*(*xp)(int (*)[4]))[3]; _Static_assert(sizeof *xp(0) == 12, \"\");", true},
		{ok, "extern int xp[3]; void gg(void) { extern int xp[]; _Static_assert(sizeof xp == 12, \"\"); }", true},
		{ok, "extern int xp[]; void gg(void) { extern int xp[3]; _Static_assert(sizeof xp == 12, \"\"); }", true},
		{ok, "void gg(void) { extern int xp[3]; { extern int xp[]; _Static_assert(sizeof xp == 12, \"\"); } }", true},
		{always, "extern int xp[2]; extern int xp[3];", true},
	})
}
