package main

import (
	"fmt"
	"testing"
)

// TestVlaWarning: -Wvla, which is on with -pedantic in C90: a message for
// every bound of an array that is no constant expression. gaston knew
// nothing of it.
func TestVlaWarning(t *testing.T) {
	const cannot = "' whose size cannot be evaluated"
	array := func(name string) string { return "1: ISO C90 forbids variable length array '" + name + "'" }
	unnamed := "1: ISO C90 forbids variable length array"
	files := map[string]string{}
	var rows []saidRow
	for i, tt := range []struct {
		src  string
		want []string
	}{
		{"int f(int n) { int a[n][3], b[3][n]; return sizeof a + sizeof b; }", []string{array("a"), array("b")}},
		{"int f(int n) { return sizeof(int[n][n]); }", []string{unnamed, unnamed}},
		{"int f(int n, int a[n]); int g(int n, int [n]);", []string{array("a"), unnamed}},
		{"int f(int n, int (*g)(int m, int b[m])) { return n; }", []string{array("b")}},
		{"int f(int n) { typedef int T[n]; T a; return sizeof a; }", []string{array("T")}},
		{"int f(int n) { int (*a[n])(void), *b[n], (*c)[n]; return 0; }", []string{array("a"), array("b"), array("c")}},
		{"int f(void) { const int n = 3; int a[n]; return sizeof a; }", []string{array("a")}},
		{"int f(void) { int a[(int)(1.5 + 1)]; return sizeof a; }", []string{"1: ISO C90 forbids array 'a" + cannot}},
		{"int f(int a[(int)(1.5 + 1)]);", []string{"1: ISO C90 forbids array 'a" + cannot}},
		{"int f(int *p, int a[]) { int c[sizeof(int)], d[] = { 1 }, e[(int)1.5]; return sizeof c + sizeof d + sizeof e; }", nil},
	} {
		name := fmt.Sprintf("v%d.c", i)
		files[name] = tt.src + "\n"
		fails := tt.want != nil
		rows = append(rows,
			saidRow{name, "-std=gnu89 -pedantic", tt.want, false},
			saidRow{name, "-std=gnu89 -pedantic-errors", tt.want, fails},
			saidRow{name, "-std=gnu89 -pedantic -Wno-vla", nil, false},
			saidRow{name, "-std=gnu17 -Wvla -pedantic-errors", tt.want, false},
			saidRow{name, "-std=gnu17 -Werror=vla", tt.want, fails},
			saidRow{name, "-std=gnu17 -pedantic-errors", nil, false})
	}
	files["ext.c"] = "int f(int n) { __extension__ int a[n]; return sizeof a; }\n"
	rows = append(rows, saidRow{"ext.c", "-std=gnu89 -pedantic-errors", nil, false}, saidRow{"ext.c", "-std=gnu89 -Wvla", []string{array("a")}, false})
	checkSaid(t, tree(t, files), rows)
}

// TestFoldedBound: in a function a bound that has a value but is no constant
// expression makes a variable length array for gcc. For gaston the array was
// one like any other.
func TestFoldedBound(t *testing.T) {
	checkForms(t, []struct{ src, want string }{
		{"int f(void) { int a[(int)(1.5 + 1)]; a[1] = 3; return a[1] + sizeof a; }", "...."},
		{"int f(void) { static int (*a)[(int)(1.5 + 1)]; return a == 0; }", "...."},
		{"int f(void) { static int a[(int)1.5]; return a[0]; }", "...."},
		{"int f(void) { static int a[(int)(1.5 + 1)]; return a[0]; }", "EEEE"},
		{"int f(void) { static int a[1][(int)(1.5 + 1)]; return a[0][0]; }", "EEEE"},
		{"int f(void) { typedef int T[(int)(1.5 + 1)]; static T a; return a[0]; }", "EEEE"},
		{"int f(void) { extern int a[(int)(1.5 + 1)]; return a[0]; }", "EEEE"},
		{"int f(void) { int a[(int)(-1.5 - 1)]; return sizeof a; }", "EEEE"},
		{"int f(void) { int a[(int)(1.5 + 1)] = { 1 }; return a[0]; }", "EEEE"},
		{"int f(int n) { switch (n) { int a[(int)(1.5 + 1)]; case 1: return 0; } return 1; }", "EEEE"},
		{"int f(void) { goto x; { int a[(int)(1.5 + 1)]; x: return a[0]; } }", "EEEE"},
	})
}
