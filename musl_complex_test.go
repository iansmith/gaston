package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gaston/internal/muslsrc"
)

// TestMuslTgmath: each macro of musl's <tgmath.h> calls, for each type of
// argument, the function that it calls under gcc, and its result has the same
// type. tgmath.want is what gcc's program prints with musl's headers; where the
// host has a gcc the test makes sure of that too.
func TestMuslTgmath(t *testing.T) {
	requireProgRunner(t)
	const src = "testdata/musl_complex/tgmath.c"
	// The program has its own fabs, fabsf and fabsl, which are called only
	// when builtin functions are off: gcc below gets the same option.
	defer func(off bool) { noBuiltin = off }(noBuiltin)
	noBuiltin = true
	obj := compileForMusl(t, src)
	want, err := os.ReadFile(strings.TrimSuffix(src, ".c") + ".want")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("gcc"); err == nil && runsNatively() {
		ref := filepath.Join(t.TempDir(), "ref")
		args := []string{"-O0", "-w", "-fno-builtin", "-nostdinc", "-o", ref}
		dirs := muslsrc.UserIncludeDirs("musl", "third-party/musl/overlay")
		for _, dir := range dirs[:len(dirs)-1] { // gcc has its own headers
			args = append(args, "-isystem", dir)
		}
		if out, err := exec.Command("gcc", append(args, src)...).CombinedOutput(); err != nil {
			t.Fatalf("gcc: %v\n%s", err, out)
		}
		if out := runOutput(t, ref); out != string(want) {
			t.Errorf("tgmath.want is not what gcc's program prints:\n%s", firstDifference(out, string(want)))
		}
	}
	bin := filepath.Join(t.TempDir(), "tgmath")
	if err := link(bin, []string{obj, buildLibgastonc(t)}); err != nil {
		t.Fatalf("link: %v", err)
	}
	if out := runOutput(t, bin); out != string(want) {
		t.Error(firstDifference(out, string(want)))
	}
}

// TestMuslComplexFunctions: the functions of musl's src/complex, compiled by
// gaston, return what they return compiled by gcc, over a table of arguments
// with zeros, infinities and NaNs. funcs.want is the output of the program
// built by gcc with the musl that gcc built (third-party/musl/reference.sh);
// where that reference exists the test makes sure of it too.
func TestMuslComplexFunctions(t *testing.T) {
	checkMuslReference(t, "testdata/musl_complex/funcs.c")
}

// TestMuslComplexBuiltins: the complex builtins that need no header call
// musl's functions, with the results that gcc's calls of them have.
func TestMuslComplexBuiltins(t *testing.T) {
	checkMuslReference(t, "testdata/musl_complex/builtins.c")
}

// checkMuslReference requires the program src, compiled by gaston and linked
// with the musl that gaston built, to print what its .want holds: the output
// of the program built by gcc with the musl that gcc built. Where that
// reference exists the test makes sure of the .want too.
func checkMuslReference(t *testing.T, src string) {
	t.Helper()
	requireProgRunner(t)
	bin := linkMusl(t, compileForMusl(t, src))
	want, err := os.ReadFile(strings.TrimSuffix(src, ".c") + ".want")
	if err != nil {
		t.Fatal(err)
	}
	const refCC = "build/musl-ref/sysroot/bin/musl-gcc"
	if _, err := os.Stat(refCC); err == nil && runsNatively() {
		ref := filepath.Join(t.TempDir(), "ref")
		if out, err := exec.Command(refCC, "-static", "-O0", "-frounding-math", "-w", "-o", ref, src).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", refCC, err, out)
		}
		if out := runOutput(t, ref); out != string(want) {
			t.Errorf("the .want of %s is not what the reference's program prints:\n%s", src, firstDifference(out, string(want)))
		}
	}
	if out := runOutput(t, bin); out != string(want) {
		t.Error(firstDifference(out, string(want)))
	}
}
