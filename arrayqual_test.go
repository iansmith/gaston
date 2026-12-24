package main

import "testing"

// TestQualifiedStar: "[const *]", a parameter array of a length that is not
// said, with qualifiers. It was a syntax error, while
// qualifiers on both sides of "static" were taken.
func TestQualifiedStar(t *testing.T) {
	checkForms(t, []struct{ src, want string }{
		{"int f(int a[const *]);", "...."},
		{"int f(int a[const volatile *], int [__restrict *], int b[const *][3]);", "...."},
		{"int f(int (*g)(int b[const *])) { return 0; }", "...."},
		{"int f(int a[*]); int f(int a[const *]); int f(int a[const 3]) { return a[0]; }", "...."},
		{"int f(int n, int *p, int a[const *p + 1], int b[const (*p)], int c[const *&n]) { return a[0]; }", "...."},
		{"int f(int a[static *]);", "EEEE"},
		{"int f(int a[const static *]);", "EEEE"},
		{"int f(int a[const *]) { return a[0]; }", "EEEE"},
		{"int f(int a[2][const *]);", "EEEE"},
		{"int f(int a[const static 3], int b[static const volatile 3]);", "...."},
		{"int f(int a[const static volatile 3]);", "EEEE"},
		{"int a[const *];", "EEEE"},
		{"struct s { int a[const *]; };", "EEEE"},
	})
}
