package main

import (
	"os"
	"strings"
	"testing"
)

// TestAlignasErrors: want is the error, "" for valid code. With
// GASTON_CHECK_GCC set, gcc must agree on which declarations are errors.
func TestAlignasErrors(t *testing.T) {
	for _, tt := range []struct{ src, want string }{
		{"_Alignas(3) int x;", "not a positive power of 2"},
		{"_Alignas(-8) int x;", "not a positive power of 2"},
		{"int n; _Alignas(n) int x;", "not an integer constant expression"},
		{"_Alignas(8.0) int x;", "not an integer constant expression"},
		{"_Alignas() int x;", "syntax error"},
		{"_Alignas int x;", "syntax error"},
		{"_Alignas(struct undef) int x;", "incomplete type"},
		{"_Alignas(1) int x;", "cannot reduce the alignment of 'x'"},
		{"_Alignas(char) int x;", "cannot reduce the alignment of 'x'"},
		{"struct s { _Alignas(2) long x[2]; };", "cannot reduce the alignment of 'x'"},
		{"void f(void) { _Alignas(short) long x; }", "cannot reduce the alignment of 'x'"},
		{"_Alignas(1) _Alignas(8) int x;", ""},
		{"_Alignas(0) int x;", ""},
		{"_Alignas(int) int x;", ""},
		{"_Alignas(8) typedef int t;", "alignment specified for typedef"},
		{"_Alignas(8) int f(void);", "alignment specified for a function"},
		{"_Alignas(8) int f(void) { return 0; }", "alignment specified for a function"},
		{"void f(_Alignas(8) int x);", "alignment specified for a parameter"},
		{"struct s { _Alignas(8) int x : 3; };", "alignment specified for a bit-field"},
		{"int x = sizeof(_Alignas(8) int);", "alignment specified for a type name"},
		{"int x __attribute__((aligned(sizeof(int))));", ""},
		{"int x __attribute__((aligned(0))), y __attribute__((aligned()));", ""},
		{"int x __attribute__((unused,\n aligned(8 + undefd)));", "undefined variable 'undefd'"},
	} {
		if got := compileError(t, tt.src); (tt.want == "") != (got == "") || !strings.Contains(got, tt.want) {
			t.Errorf("%s\n\tgot %q, want %q", tt.src, got, tt.want)
		}
		if os.Getenv("GASTON_CHECK_GCC") != "" {
			checkGCCAccepts(t, tt.src, tt.src, tt.want == "")
		}
	}
}
