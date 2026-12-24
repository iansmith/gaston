package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// sameAsGcc requires the program in src to print what gcc's program prints,
// with gaston's default runtime and with musl. gccFlags are for gcc alone.
func sameAsGcc(t *testing.T, src string, gccFlags ...string) {
	t.Helper()
	requireInterop(t)
	want := gccOutput(t, src, gccFlags...)
	dir := t.TempDir()
	obj, bin := filepath.Join(dir, "p.o"), filepath.Join(dir, "p")
	if err := compileObjPath(src, obj, []string{"third-party/picolibc/output/include"}); err != nil {
		t.Fatal(err)
	}
	if err := link(bin, []string{obj, buildLibgastonc(t)}); err != nil {
		t.Fatal(err)
	}
	if got := runOutput(t, bin); got != want {
		t.Errorf("%s\n%s", src, firstDifference(got, want))
	}
	if got := runOutput(t, linkMusl(t, compileForMusl(t, src))); got != want {
		t.Errorf("%s with musl\n%s", src, firstDifference(got, want))
	}
}

// TestEmptyArrayInit: an array whose bound comes from an empty initializer has
// no elements, at file scope, in a function, static and as a compound literal.
// An array declared with [0] keeps that bound: what is said of initializers
// beyond the bound of any array is said of its initializers too.
func TestEmptyArrayInit(t *testing.T) {
	sameAsGcc(t, "testdata/emptyinit/empty.c")
	for _, tt := range [][2]string{
		{"int a[0] = {1, 2};", "int a[2] = {1, 2, 3, 4};"},
		{"void f(void) { int a[0] = {1}; }", "void f(void) { int a[1] = {1, 2}; }"},
		{"char a[0] = \"abc\";", "char a[2] = \"abcde\";"},
	} {
		zero, some := compileError(t, tt[0]), compileError(t, tt[1])
		if strings.ReplaceAll(zero, " 0 ", " 2 ") != some {
			t.Errorf("%s: %q, but %s: %q", tt[0], zero, tt[1], some)
		}
	}
}
