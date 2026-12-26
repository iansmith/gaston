package main

import (
	"os"
	"path/filepath"
	"testing"

	"gaston/internal/muslsrc"
)

// compileForMusl compiles a program against musl's headers, with the switches
// programs for a gaston-built musl need.
func compileForMusl(t *testing.T, src string, defines ...string) string {
	t.Helper()
	if _, err := os.Stat("musl/include"); err != nil {
		t.Skip("no musl source tree in musl/")
	}
	defer func(old bool) { useQuad = old }(useQuad)
	useQuad = true
	obj := filepath.Join(t.TempDir(), "prog.o")
	opts := sweepOptions{includes: muslsrc.UserIncludeDirs("musl", "third-party/musl/overlay"), noStdInc: true}
	if class := compileUnit(muslUnit{src, defines}, opts, obj); class != "" {
		t.Fatalf("%s %v: %s", src, defines, class)
	}
	return obj
}

// TestMuslSignalFrame: ucontext_t is the kernel's, also where -mlong-double-64
// takes the 16 bytes from long double that musl's header counts on.
func TestMuslSignalFrame(t *testing.T) {
	compileForMusl(t, "testdata/musl_thread/ucontext.c")
	defer func(old bool) { useLongDouble64 = old }(useLongDouble64)
	useLongDouble64 = true
	compileForMusl(t, "testdata/musl_thread/ucontext.c")
	compileForMusl(t, "testdata/musl_thread/ucontext.c", "_GNU_SOURCE")
}

// TestMuslCancel cancels threads blocked in system calls.
func TestMuslCancel(t *testing.T) {
	requireProgRunner(t)
	got := runOutput(t, linkMusl(t, compileForMusl(t, "testdata/musl_thread/cancel.c")))
	if want := "cleanup read\nread: canceled\ncleanup cond\ncond: canceled\n"; got != want {
		t.Errorf("got\n%swant\n%s", got, want)
	}
}
