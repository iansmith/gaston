package main

import (
	"os"
	"testing"
)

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

// TestTagAfterSubstatement: in C90 a selection or iteration statement and its
// substatements are no blocks, so a tag that one defines is known after it.
func TestTagAfterSubstatement(t *testing.T) {
	src := `static long buf[9];
int f(int c) { if (c) (void)sizeof(struct S { int k; }); { struct S s; s.k = 1; } struct S s; while (c) c = sizeof(enum E { A = 3 }); return A + (s.k = 0); }
int g(int n) { if (n) n = sizeof *((struct T { int (*k)[n]; } *)buf)->k; struct T *s = (void *)buf; return sizeof *s->k; }
`
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	dir := tree(t, map[string]string{"t.c": src})
	for _, cc := range compilers {
		for std, refused := range map[string]bool{"gnu89": false, "c90": false, "gnu99": true, "gnu17": true} {
			r := runIn(t, dir, cc, "-std="+std, "-w", "-c", "-o", os.DevNull, "t.c")
			if got := r.status != 0; got != refused {
				t.Errorf("%s -std=%s: refused: %v\n%s", cc, std, got, r.stderr)
			}
		}
	}
}
