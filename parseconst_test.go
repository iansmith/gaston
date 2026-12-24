package main

import "testing"

// TestPointerConstants: a pointer is no integer constant, though its value is
// known. gaston took "int a[(int *)4]", "case (int *)0:" and the others.
func TestPointerConstants(t *testing.T) {
	checkForms(t, []struct{ src, want string }{
		{"int a[(int *)4];", "EEEE"},
		{"int f(void) { return sizeof(int[(void *)1]); }", "EEEE"},
		{"enum { E = (int *)1 };", "EEEE"},
		{"struct { int a : (int *)1; } s;", "EEEE"},
		{"_Static_assert((int *)1, \"\");", "EEEE"},
		{"_Alignas((int *)8) int x;", "EEEE"},
		{"int a[2] = {[(int *)0] = 1};", "EEEE"},
		{"int f(int x) { switch (x) { case (int *)0: return 1; } return 0; }", "EEEE"},
		{"int f(int x) { switch (x) { case (long)(int *)4: return 1; } return 0; }", "...."},
		{"enum { A = (int *)0 == 0, B = !(int *)4, C = (int)(long)(int *)5 }; int a[C];", "...."},
	})
}
