package main

import "testing"

// pointedBoundForms define a structure or union with a member that points to
// an array of run-time bound, in places where the definition was once put in
// front of a declaration that its bound refers to.
var pointedBoundForms = []struct{ src, want string }{
	{"void f(void) { int n = 3, k = sizeof *((struct { int (*p)[n]; } *)0)->p; }", "...."},
	{"void f(void) { for (int n = 3; sizeof *((struct { int (*p)[n]; } *)0)->p < 9; n++) ; }", "...."},
	{"void f(void) { int n = 3; struct { int (*p)[n]; } a, *b = &a; }", "...."},
	// The attribute is applied to a union that has been defined already.
	{"void f(int n) { typedef union { int (*p)[n]; int *q; } T __attribute__((transparent_union)); }", "...."},
	// The size does not outlive the substatement.
	{"void f(int n) { goto l; if (n) n = sizeof *((struct { int (*p)[n]; } *)0)->p; l: ; }", "...."},
	{"void f(int n) { goto l; for (; sizeof *((struct { int (*p)[n]; } *)0)->p < 9; n++) l: ; }", "EEEE"},
}

func TestPointedBoundForms(t *testing.T) { checkForms(t, pointedBoundForms) }
