package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

// abiGcc compiles with gcc in the large code model, which reaches data through
// absolute literal pools, as gaston's own code does. link_reloc_test.go has gcc's
// normal code.
func abiGcc(opt string, defines ...string) abiCC {
	return abiCC{"gcc" + opt, func(src, obj string) error {
		args := []string{"-c", opt, "-w", "-ffreestanding", "-fno-builtin",
			"-fno-pic", "-mcmodel=large", "-mpc-relative-literal-loads", "-fno-optimize-sibling-calls",
			"-fno-stack-protector", "-fno-asynchronous-unwind-tables"}
		for _, d := range defines {
			args = append(args, "-D"+d)
		}
		out, err := exec.Command("gcc", append(args, "-o", obj, src)...).CombinedOutput()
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
	paths := make([]string, len(srcs))
	for i, src := range srcs {
		paths[i] = filepath.Join("testdata/abi", src)
	}
	return runABIPaths(t, paths, ccs)
}

// runABIPaths is runABI for sources that are anywhere.
func runABIPaths(t *testing.T, srcs []string, ccs []abiCC) string {
	t.Helper()
	cmd := progCmd(buildABI(t, srcs, ccs))
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("run: %v\nstdout: %s", err, out)
	}
	return string(out)
}

// buildABI compiles each source with its compiler and links the objects with
// the output helpers into a program, whose path it returns.
func buildABI(t *testing.T, srcs []string, ccs []abiCC) string {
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
		if err := ccs[i].compile(src, obj); err != nil {
			t.Fatalf("%s: compile %s: %v", ccs[i].name, src, err)
		}
		inputs = append(inputs, obj)
	}
	bin := filepath.Join(dir, "prog")
	if err := link(bin, append(inputs, buildLibgastonc(t))); err != nil {
		t.Fatalf("link: %v", err)
	}
	return bin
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
		"builtins",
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
		"va",
		"printf",
		"layout",
		"complex",
		"complexint",
		"pack",
		"transparent",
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

// TestABIInteropQuad: with the types of -musl, long double is gcc's, so gcc and
// gaston compile the same text, and every bit crosses. The headers that stand a
// vector for gaston's other long double take the real one with GASTON defined.
// The linker supplies the arithmetic in place of libgcc.
func TestABIInteropQuad(t *testing.T) {
	requireInterop(t)
	defer func(old bool) { useQuad = old }(useQuad)
	gaston := abiCC{"gaston", func(src, obj string) error {
		useQuad = true
		defer func() { useQuad = false }()
		return compileObjPath(src, obj, nil, "GASTON")
	}}
	ccs := []abiCC{gaston, abiGcc("-O0", "GASTON"), abiGcc("-O2", "GASTON")}
	for _, name := range []string{"quad", "wide", "hfa", "va", "layout", "complex", "pack", "transparent"} {
		for _, caller := range ccs {
			for _, callee := range ccs {
				t.Run(name+"/"+caller.name+"_calls_"+callee.name, func(t *testing.T) {
					checkABI(t, name, runABI(t, []string{name + "_caller.c", name + "_callee.c"}, []abiCC{caller, callee}))
				})
			}
		}
	}
}

// TestABIComplexLongDouble64: under -mlong-double-64 gaston's long double
// _Complex travels as gcc's double _Complex, which is what the gcc side of
// complex.h declares with LD64.
func TestABIComplexLongDouble64(t *testing.T) {
	requireInterop(t)
	defer func(old bool) { useLongDouble64 = old }(useLongDouble64)
	useLongDouble64 = true
	ccs := []abiCC{abiGaston(), abiGcc("-O0", "LD64"), abiGcc("-O2", "LD64")}
	for _, caller := range ccs {
		for _, callee := range ccs {
			t.Run(caller.name+"_calls_"+callee.name, func(t *testing.T) {
				checkABI(t, "complex", runABI(t, []string{"complex_caller.c", "complex_callee.c"}, []abiCC{caller, callee}))
			})
		}
	}
}

// TestVarargsErrors checks that misuse of the varargs builtins is diagnosed;
// each of these used to compile to a program that read stray memory.
func TestVarargsErrors(t *testing.T) {
	for _, tt := range []struct{ name, src, want string }{
		{"start_fixed", "void f(int n) { __builtin_va_list ap; __builtin_va_start(ap, n); }", "fixed arguments"},
		{"start_type", "void f(int n, ...) { long x; __builtin_va_start(x, n); }", "not a va_list"},
		{"copy_type", "void f(__builtin_va_list a) { long x; __builtin_va_copy(a, x); }", "not a va_list"},
		{"arg_type", "int f(int n) { return __builtin_va_arg(n, int); }", "not a va_list"},
		{"raw_pointer", "void f(int n, ...) { __builtin_va_list ap; ap = __va_start(); }", "non-struct"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			lex := newLexer(tt.src, tt.name)
			yyParse(lex)
			if lex.errors > 0 || lex.result == nil {
				t.Fatal("does not parse")
			}
			err := semCheck(lex.result, false)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %v, want one containing %q", err, tt.want)
			}
		})
	}
}

// TestPlan9Unsupported checks that the -asm backend refuses calls it would
// otherwise compile to the wrong registers.
func TestPlan9Unsupported(t *testing.T) {
	for _, tt := range []struct{ name, src, want string }{
		{"plain", "long f(long a, double b) { return a; } long g(void) { return f(1, 2.0); }", ""},
		{"variadic", "void f(int n, ...) { }", "variadic"},
		{"stack", "void f(int a, int b, int c, int d, int e, int f, int g, int h, int i) { }", "on the stack"},
		{"stack_call", "void f(); void g(void) { f(1, 2, 3, 4, 5, 6, 7, 8, 9); }", "on the stack"},
		{"aligned", "void f(void) { _Alignas(32) char a[1]; }", "alignment 32 of local"},
		{"hfa", "struct s { double a, b; }; void f(struct s x) { }", "FP registers"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			lex := newLexer(tt.src, tt.name)
			yyParse(lex)
			if lex.errors > 0 || lex.result == nil {
				t.Fatal("does not parse")
			}
			if err := semCheck(lex.result, false); err != nil {
				t.Fatal(err)
			}
			err := checkPlan9(genIR(lex.result))
			if tt.want == "" {
				if err != nil {
					t.Error(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %v, want one containing %q", err, tt.want)
			}
		})
	}
}
