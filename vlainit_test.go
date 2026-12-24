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
