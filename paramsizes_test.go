package main

import "testing"

// TestParamBoundSizes: a variable length array type in the bound of a
// parameter, whose size gaston had no place to compute for. What the sizes
// are, testdata/c23/paramsizes.c tells.
func TestParamBoundSizes(t *testing.T) {
	checkForms(t, []struct{ src, want string }{
		{"int n; int f(int a[sizeof(int[n])]);", "...."},
		{"int f(int n, int a[sizeof(int[n])]);", "...."},
		{"int f(int n, int a[3][sizeof(int[n])]) { return a[0][1]; }", "...."},
		{"int f(int n, int a[sizeof *(int (*)[n])0]) { return a[0]; }", "...."},
		{"int f(int n, int a[(long)(int (*)[n])0]) { return a[0]; }", "...."},
		{"int f(int n, int (*g)(int m, int a[sizeof(int[m])]), int b[sizeof(int[n])]) { return n; }", "...."},
		{"int f(int n, int a[({ int b[n]; sizeof(int[n]); })]) { return a[0]; }", "EEEE"},
		{"int f(n, a) int n; int a[sizeof(int[n]) + sizeof __func__]; { return a[0]; }", "...."},
		{"typedef int F(int n, int a[sizeof(int[n])]); F f;", "...."},
		{"struct s { int (*f)(int n, int a[sizeof(int[n])]); } s; int g(int n) { return sizeof(int[n]); }", "...."},
		{"void *p = (int (*)(int n, int a[sizeof(int[n])]))0;", "...."},
		{"int f(int a[sizeof(int[n])], int n) { return a[0]; }", "EEEE"},
		{"int n; int a[sizeof(int[n])];", "EEEE"},
		{"int n; int a = sizeof(int[n]);", "EEEE"},
		{"int n; int a[1] = { sizeof(int[n]) };", "EEEE"},
		{"int n; struct s { int a[sizeof(int[n])]; };", "EEEE"},
	})
}
