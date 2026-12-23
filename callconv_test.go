package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The AAPCS64 tests. A calling convention that is wrong in the same way on
// both sides of a call passes any gaston-only test, so each rule is tested as
// a caller file and a callee file compiled by every combination of gaston,
// gcc -O0 and gcc -O2, and linked by gaston's linker.

// abiCC is one compiler for one side of an interop test.
type abiCC struct {
	name    string
	compile func(src, obj string) error
}

func abiGaston() abiCC {
	return abiCC{"gaston", func(src, obj string) error { return compileObjPath(src, obj, nil, "GASTON") }}
}

// abiGcc compiles with gcc. gaston's linker applies only ABS64 and CALL26
// relocations: the large code model reaches data through absolute literal
// pools, loaded PC-relative, instead of ADRP, and without sibling-call optimisation every call is
// a BL.
func abiGcc(opt string) abiCC {
	return abiCC{"gcc" + opt, func(src, obj string) error {
		out, err := exec.Command("gcc", "-c", opt, "-w", "-ffreestanding", "-fno-builtin",
			"-fno-pic", "-mcmodel=large", "-mpc-relative-literal-loads", "-fno-optimize-sibling-calls",
			"-fno-stack-protector", "-fno-asynchronous-unwind-tables",
			"-o", obj, src).CombinedOutput()
		if err != nil {
			return fmt.Errorf("gcc: %v\n%s", err, out)
		}
		return nil
	}}
}

// requireInterop skips unless gcc can build native objects for this host.
func requireInterop(t *testing.T) {
	t.Helper()
	if !runsNatively() {
		t.Skip("gcc interop needs a linux/arm64 host")
	}
	if _, err := exec.LookPath("gcc"); err != nil {
		t.Skip("gcc not found in PATH; skipping interop tests")
	}
}

// runABI compiles each source with its compiler, links the objects with the
// output helpers and returns the program's stdout.
func runABI(t *testing.T, srcs []string, ccs []abiCC) string {
	t.Helper()
	dir, err := os.MkdirTemp(testTmp, "abi-")
	if err != nil {
		t.Fatal(err)
	}
	io := filepath.Join(dir, "io.o")
	if err := compileObjPath("testdata/abi/io.c", io, nil); err != nil {
		t.Fatalf("compile io.c: %v", err)
	}
	inputs := []string{io}
	for i, src := range srcs {
		obj := filepath.Join(dir, fmt.Sprintf("%d.o", i))
		if err := ccs[i].compile(filepath.Join("testdata/abi", src), obj); err != nil {
			t.Fatalf("%s: compile %s: %v", ccs[i].name, src, err)
		}
		inputs = append(inputs, obj)
	}
	bin := filepath.Join(dir, "prog")
	if err := link(bin, append(inputs, buildLibgastonc(t))); err != nil {
		t.Fatalf("link: %v", err)
	}
	cmd := progCmd(bin)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("run: %v\nstdout: %s", err, out)
	}
	return string(out)
}

// checkABI compares a program's output with testdata/abi/<name>.want.
func checkABI(t *testing.T, name, got string) {
	t.Helper()
	want, err := os.ReadFile("testdata/abi/" + name + ".want")
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// TestABISingle runs one-file programs compiled by gaston. Like the interop
// tests' expectations, theirs come from testdata/abi/mkwant.sh.
func TestABISingle(t *testing.T) {
	requireProgRunner(t)
	for _, name := range []string{
		"frame_large",
		"structval",
	} {
		t.Run(name, func(t *testing.T) {
			checkABI(t, name, runABI(t, []string{name + ".c"}, []abiCC{abiGaston()}))
		})
	}
}

// TestABIInterop runs testdata/abi/<name>_caller.c against <name>_callee.c for
// every pair of compilers. want was checked against gcc on both sides, which
// is one of the pairs.
func TestABIInterop(t *testing.T) {
	requireInterop(t)
	ccs := []abiCC{abiGaston(), abiGcc("-O0"), abiGcc("-O2")}
	for _, name := range []string{
		"scalar",
		"unspec",
		"wide",
		"struct",
		"hfa",
	} {
		for _, caller := range ccs {
			for _, callee := range ccs {
				t.Run(name+"/"+caller.name+"_calls_"+callee.name, func(t *testing.T) {
					checkABI(t, name, runABI(t, []string{name + "_caller.c", name + "_callee.c"}, []abiCC{caller, callee}))
				})
			}
		}
	}
}
