package main

import "testing"

// TestVLAEmptyInitializer: gcc 13 takes "{}", from C23, for a variable length
// array and clears it. Where the type came from typeof gaston took any
// initializer and ignored it.
func TestVLAEmptyInitializer(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ifPedantic, "int xa[i] = {};", false},
		{ifPedantic, "int xa[2][i] = {}, xb[i][2] = {};", false},
		{ifPedantic, "typedef int xt[i]; const xt xa = {};", false},
		{ifPedantic, "int xb[i]; __typeof__(xb) xa = {};", false},
		{ifPedantic, "for (int xa[i] = {};;) (void)xa;", false},
		{always, "int xa[i] = {0};", false},
		{always, "int xa[2][i] = {{}, {}};", false},
		{always, "char xa[i] = \"ab\";", false},
		{always, "int xb[i]; __typeof__(xb) xa = {0};", false},
		{always, "int xb[i]; __typeof__(xb) xa = xb;", false},
		{always, "static int xa[i] = {};", false},
		{always, "(void)(int[i]){};", false},
	})
	checkGccProgram(t, "testdata/vla_empty_init.want", "testdata/vla_empty_init.c")
}

// TestSizesInParameterLists: the bound of an array type in a parameter list
// may have the size of a variable length array in it, as in
// "int (*a)[sizeof(char[n])]". gaston refused that at file scope.
func TestSizesInParameterLists(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "int xf(int n, int a[sizeof(int[n])]);", true},
		{ok, "int xf(int n, int (*a)[sizeof(int (*)[n])]);", true},
		{ok, "int xf(int n, int (*a)[(*(int (*)[n])0)[0]]);", true},
		{ok, "int xg; int xf(int (*a)[sizeof(char[xg])]) { return sizeof *a; }", true},
		{ok, "int (*xf)(int n, int a[sizeof(int[n])]);", true},
		{ok, "typedef int xf(int n, int a[sizeof(int[n])]);", true},
		{always, "int xf(int n, int a[sizeof(int[unknown])]);", true},
		{always, "int xf(int a[sizeof(int[later])], int later);", true},
		{always, "int xf(int n, int a[sizeof(int[n * 1.5])]) { return 0; }", true},
		{always, "int xf(int n, int a[sizeof(int[-1])]);", true},
		{always, "int xg; int xa[sizeof(int[xg])];", true},
		{always, "int xg; enum { XE = sizeof(int[xg]) };", true},
	})
	checkGccProgram(t, "testdata/vla_param_sizes.want", "testdata/vla_param_sizes.c")
}

// TestFunctionVariablyModified: a function has linkage, and so no variably
// modified type (C11 6.7.6.2p2), not even where it is declared in a block.
// gaston took such declarations.
func TestFunctionVariablyModified(t *testing.T) {
	checkSeverities(t, []sevTest{
		{always, "int (*xf(void))[i];", false},
		{always, "extern int (*xf(void))[i];", false},
		{always, "typedef int xt[i]; xt *xf(void);", false},
		{always, "typedef int xt[i]; typedef xt *xg(void); xg xf;", false},
		{ok, "int (*(*xf)(void))[i]; (void)xf;", false},
		{ok, "typedef int xt[i]; typedef xt *xf(void); xf *xg; (void)xg;", false},
		{ok, "int xa[i]; __typeof__(&xa) xf(void);", false},
		{ok, "int xf(int (*a)[i]);", false},
	})
}
