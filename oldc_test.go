package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The tests of oldc.go. The reference is gcc 13: the expected outputs come
// from it (testdata/oldc/mkwant.sh), and with GASTON_CHECK_GCC set the tests
// run it again and compare.

// oldCPrograms are the programs of testdata/oldc, each with the output and the
// exit status that gcc's build of it has.
var oldCPrograms = []string{
	"knr_define",
	"knr_promote",
	"knr_proto",
	"knr_main",
	"noproto_call",
}

func TestOldCPrograms(t *testing.T) {
	requireProgRunner(t)
	lib := buildLibgastonc(t)
	for _, name := range oldCPrograms {
		t.Run(name, func(t *testing.T) {
			src := filepath.Join("testdata", "oldc", name+".c")
			want, err := os.ReadFile(strings.TrimSuffix(src, ".c") + ".out")
			if err != nil {
				t.Fatal(err)
			}
			dir, err := os.MkdirTemp(testTmp, "oldc-")
			if err != nil {
				t.Fatal(err)
			}
			obj, bin := filepath.Join(dir, name+".o"), filepath.Join(dir, name)
			if _, err := quietly(t, func() error { return compileObjPath(src, obj, nil) }); err != nil {
				t.Fatalf("compile: %v", err)
			}
			if err := link(bin, []string{obj, lib}); err != nil {
				t.Fatalf("link: %v", err)
			}
			if got := outputAndStatus(t, progCmd(bin)); got != string(want) {
				t.Errorf("got\n%swant\n%s", got, want)
			}
			if os.Getenv("GASTON_CHECK_GCC") != "" && runsNatively() {
				ref := filepath.Join(dir, name+".gcc")
				if out, err := exec.Command("gcc", "-w", "-o", ref, src).CombinedOutput(); err != nil {
					t.Fatalf("gcc: %v\n%s", err, out)
				}
				if got := outputAndStatus(t, exec.Command(ref)); got != string(want) {
					t.Errorf("gcc disagrees with %s.out:\n%s", name, got)
				}
			}
		})
	}
}

// outputAndStatus runs cmd and returns its output followed by "exit N".
func outputAndStatus(t *testing.T, cmd *exec.Cmd) string {
	t.Helper()
	out, err := cmd.Output()
	status := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() >= 0 {
		status = exit.ExitCode()
	} else if err != nil {
		t.Fatalf("run: %v", err)
	}
	return fmt.Sprintf("%sexit %d\n", out, status)
}

// quietly calls f and returns what it wrote to stderr.
func quietly(t *testing.T, f func() error) (string, error) {
	t.Helper()
	log, err := os.CreateTemp(testTmp, "stderr-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(log.Name())
	defer log.Close()
	saved := os.Stderr
	os.Stderr = log
	err = f()
	os.Stderr = saved
	diags, rerr := os.ReadFile(log.Name())
	if rerr != nil {
		t.Fatal(rerr)
	}
	return string(diags), err
}

// TestOldCInterop: an old-style definition takes its arguments as gcc's does,
// and callers without a prototype pass them as gcc's do.
func TestOldCInterop(t *testing.T) {
	requireInterop(t)
	ccs := []abiCC{abiGaston(), abiGcc("-O0"), abiGcc("-O2")}
	for _, caller := range ccs {
		for _, callee := range ccs {
			t.Run(caller.name+"_calls_"+callee.name, func(t *testing.T) {
				var got string
				quietly(t, func() error {
					got = runABI(t, []string{"knr_caller.c", "knr_callee.c"}, []abiCC{caller, callee})
					return nil
				})
				checkABI(t, "knr", got)
			})
		}
	}
}

// oldCModes are the options under which the diagnostics are tested: GCC makes
// most of what C99 removed a warning, nothing at all in C90, and an error
// with -pedantic-errors.
var oldCModes = [][]string{
	nil,
	{"-std=c99"},
	{"-std=gnu89"},
	{"-pedantic-errors"},
	{"-std=gnu89", "-pedantic-errors"},
}

// oldCCase is a translation unit with what the compiler does with it in each
// of oldCModes: '.' accepts it silently, 'w' warns, 'E' rejects it. msg is part
// of the first diagnostic in the first mode that has one.
type oldCCase struct {
	src, want, msg string
}

// verdict compiles src under the options mode. It returns '.', 'w' or 'E' and
// the diagnostics.
func oldCVerdict(t *testing.T, src string, mode []string) (byte, string) {
	t.Helper()
	savedStd, savedPedantic := cStd, pedanticErrors
	defer func() { cStd, pedanticErrors = savedStd, savedPedantic }()
	for _, opt := range mode {
		if name, ok := strings.CutPrefix(opt, "-std="); ok {
			std, err := parseCStandard(name)
			if err != nil {
				t.Fatal(err)
			}
			cStd = std
		} else if opt == "-pedantic-errors" {
			pedanticErrors = true
		} else {
			t.Fatalf("unknown option %s", opt)
		}
	}
	dir, err := os.MkdirTemp(testTmp, "oldc-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "t.c")
	if err := os.WriteFile(file, []byte(src+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	diags, err := quietly(t, func() error { return compileObjPath(file, filepath.Join(dir, "t.o"), nil) })
	switch {
	case err != nil:
		return 'E', diags + err.Error()
	case strings.Contains(diags, "warning:"):
		return 'w', diags
	}
	return '.', diags
}

// gccVerdict is oldCVerdict for gcc.
func gccVerdict(t *testing.T, src string, mode []string) byte {
	t.Helper()
	cmd := exec.Command("gcc", append(append([]string(nil), mode...), "-fsyntax-only", "-x", "c", "-")...)
	cmd.Stdin = strings.NewReader(src + "\n")
	out, err := cmd.CombinedOutput()
	switch {
	case err != nil:
		return 'E'
	case strings.Contains(string(out), "warning:"):
		return 'w'
	}
	return '.'
}

// checkOldC runs the cases, and gcc on them if GASTON_CHECK_GCC is set.
func checkOldC(t *testing.T, cases []oldCCase) {
	checkGCC := os.Getenv("GASTON_CHECK_GCC") != ""
	for _, tt := range cases {
		if len(tt.want) != len(oldCModes) {
			t.Fatalf("%s: %d verdicts for %d modes", tt.src, len(tt.want), len(oldCModes))
		}
		got, gcc, first := "", "", ""
		for i, mode := range oldCModes {
			v, diags := oldCVerdict(t, tt.src, mode)
			got += string(v)
			if first == "" && v != '.' {
				first = diags
				if v != tt.want[i] || !strings.Contains(diags, tt.msg) {
					t.Errorf("%s\n\t%v: got %q, want %q", tt.src, mode, diags, tt.msg)
				}
			}
			if checkGCC {
				gcc += string(gccVerdict(t, tt.src, mode))
			}
		}
		if got != tt.want {
			t.Errorf("%s\n\tgot %s, want %s: %s", tt.src, got, tt.want, first)
		}
		if checkGCC && gcc != tt.want {
			t.Errorf("%s\n\tgcc has %s, the test wants %s", tt.src, gcc, tt.want)
		}
	}
}

// TestOldStyleDefinitions: what is valid in an old-style function definition,
// and next to a prototype of the same function.
func TestOldStyleDefinitions(t *testing.T) {
	checkOldC(t, []oldCCase{
		// the parameters and their declarations
		{"int f(a, b) int a; char *b; { return a; }", ".....", ""},
		{"int f(a, b, c) int a; char b, *c; { return a + b + *c; }", ".....", ""},
		{"int f(a, b) int a; { return a + b; }", "ww.E.", "type of 'b' defaults to 'int'"},
		{"int f(a) register int a; { return a; }", ".....", ""},
		{"int f(a) int a[]; { return a[0]; }", ".....", ""},
		{"int f(a) int a(); { return a(); }", ".....", ""},
		{"int f(a) struct s { int x; } a; { return a.x; }", ".....", ""},
		{"int f(a) const int a; { a = 1; return a; }", "EEEEE", "read-only"},
		{"int main(argc, argv) int argc; char **argv; { return 0; }", ".....", ""},
		{"int (f)(a) int a; { return a; }", ".....", ""},
		{"int (*f(a))() int a; { return 0; }", ".....", ""},
		{"int f(a) int a; int a; { return a; }", "EEEEE", "redefinition of parameter 'a'"},
		{"int f(a) int a, a; { return a; }", "EEEEE", "redefinition of parameter 'a'"},
		{"int f(a) int b; { return a; }", "EEEEE", "declaration for parameter 'b' but no such parameter"},
		{"int f() int a; { return 0; }", "EEEEE", "declaration for parameter 'a' but no such parameter"},
		{"int f(a) int a = 1; { return a; }", "EEEEE", ""},
		{"int f(a) static int a; { return a; }", "EEEEE", "storage class specified for a parameter"},
		{"int f(a) int a; typedef int T; { return a; }", "EEEEE", "storage class specified for a parameter"},
		{"int f(a) void a; { return 0; }", "EEEEE", "parameter 'a' declared with void type"},
		{"int f(a) struct u a; { return 0; }", "EEEEE", "incomplete type"},
		{"int f(int a) int b; { return a; }", "EEEEE", "old-style parameter declarations in prototyped function definition"},
		{"int f(a, a) int a; { return a; }", "EEEEE", "multiple parameters named 'a'"},
		{"int f(a, ...) int a; { return a; }", "EEEEE", "syntax error"},
		{"int f(a,) int a; { return a; }", "EEEEE", "syntax error"},
		{"typedef int T; int f(a, T) int a; { return 0; }", "EEEEE", "syntax error"},
		{"int f(a) a; { return 0; }", "EEEEE", "syntax error"},
		{"int x(a) int a;;", "EEEEE", "syntax error"},
		{"int f(a) int a; int g(b) int b; { return 0; } { return 0; }", "EEEEE", ""},
		{"int f(a) int a; struct t { int x; }; { return a; }", "wwwEE", "empty declaration"},
		{"int f(a) int a; { int a; return a; }", "EEEEE", "redeclaration of 'a'"},
		// what the declarations of the parameters declare belongs to the function
		{"int f(a) struct s { int x; } a; { struct s b; b = a; return b.x; } struct s { long y; }; long g(struct s *p) { return p->y; }", ".....", ""},
		{"int f(a, b) struct s { int x; } a; struct s *b; { return a.x + b->x; }", ".....", ""},
		{"int f(a, b) enum { A, B } a; int b[B + 1]; { return sizeof(int[B]); } int B;", ".....", ""},
		{"int f(a) struct s { int x; } a; { return a.x; } int g(void) { struct s v; return 0; }", "EEEEE", "incomplete type"},
		{"int f(a) register float a; { return &a != 0; }", "EEEEE", "address of register variable 'a'"},
		{"int f(a) int a; { return a; } __attribute__((weak)) int g(b, c) int b, c; { return b; }", ".....", ""},
		{"static int __attribute__((noinline)) g(b) int b; { return b; } int h(void) { return g(1); }", ".....", ""},
		{"int f(a, b) int a, b; { return a; } int f(a, b) int a, b; { return a; }", "EEEEE", "redeclaration of function 'f'"},
		// an identifier list where no function is defined
		{"int f(a, b);", "wwwEE", "parameter names (without types) in function declaration"},
		{"void g(void) { int f(a, b); }", "wwwEE", "parameter names (without types) in function declaration"},
		{"int (*f(a))(b) int a; { return 0; }", "wwwEE", "parameter names (without types) in function declaration"},
		{"int f(a) int (*a)(b); { return 0; }", "wwwEE", "parameter names (without types) in function declaration"},

		// calls of a function without a prototype are not checked
		{"int f(a, b) int a; char *b; { return a; } int g(void) { return f(1); }", ".....", ""},
		{"int f(a, b) int a; char *b; { return a; } int g(void) { return f(1, \"x\", 3); }", ".....", ""},
		{"int f(a) char *a; { return 0; } int g(void) { return f(1); }", ".....", ""},
		{"int f(a) int a; { return f(a - 1, 2); }", ".....", ""},
		{"int f(); int g(void) { return f(1, 2.0, \"x\"); }", ".....", ""},
		{"int f(a) { return a; } int (*p)(int) = f; int (*q)(void) = f;", "ww.E.", "type of 'a' defaults to 'int'"},

		// a prototype before the definition gives the function its type
		{"int f(int); int f(x) char x; { return x; }", ".....", ""},
		{"int f(double); int f(x) float x; { return x; }", ".....", ""},
		{"int f(const int); int f(a) int a; { return 0; }", ".....", ""},
		{"int f(int *); int f(a) int a[]; { return 0; }", ".....", ""},
		{"void g(void) { int f(int); } int f(a) char a; { return 0; }", ".....", ""},
		{"int f(float); int f(x) float x; { return x; }", "...EE", "promoted argument 'x' doesn't match prototype"},
		{"int f(char); int f(x) char x; { return x; }", "...EE", "promoted argument 'x' doesn't match prototype"},
		{"static int f(float); static int f(x) float x; { return x; }", ".....", ""},
		{"int f(int, int); int f(x) int x; { return x; }", "EEEEE", "number of arguments doesn't match prototype"},
		{"int f(void); int f(a) int a; { return 0; }", "EEEEE", "number of arguments doesn't match prototype"},
		{"int f(int); int f() { return 0; }", "EEEEE", "number of arguments doesn't match prototype"},
		{"int f(void); int f() { return 0; }", ".....", ""},
		{"int f(short); int f(a) int a; { return 0; }", "EEEEE", "argument 'a' doesn't match prototype"},
		{"long f(int); int f(a) int a; { return 0; }", "EEEEE", "conflicting types for 'f'"},
		{"int f(int, ...); int f(a) int a; { return a; }", "wwwww", "'f' defined as variadic function without prototype"},
		{"int f(double a) { return 0; } int f(a) float a; { return 0; }", "EEEEE", "redeclaration of function 'f'"},
		{"int f(a, b) int a; long b; { return a; } int f(int, long); int g(void) { return f(1, 2); }", "wwwww", "follows non-prototype definition"},
		{"int f(int, long); int f(a, b) int a; long b; { return a; } int g(void) { return f(1); }", "EEEEE", "'f' expects 2 args, got 1"},

		// a prototype after the definition must take what its callers pass
		{"int f(a) int a; { return 0; } int f();", ".....", ""},
		{"int f(x) int x; { return x; } int f(int);", "wwwww", "prototype for 'f' follows non-prototype definition"},
		{"int f(x) float x; { return x; } int f(double);", "wwwww", "prototype for 'f' follows non-prototype definition"},
		{"int f(a) int a; { return 0; } int f(const int);", "wwwww", "prototype for 'f' follows non-prototype definition"},
		{"int f(x) unsigned short x; { return x; } int f(int);", "wwwww", "prototype for 'f' follows non-prototype definition"},
		{"enum e { A }; int f(x) enum e x; { return x; } int f(unsigned); int f(enum e);", "wwwww", "prototype for 'f' follows non-prototype definition"},
		{"int f(a) float a; { return 0; } void g(void) { int f(double); }", "wwwww", "prototype for 'f' follows non-prototype definition"},
		{"int f(x, y) float x; { return x; } int f(double, int);", "wwwEw", "type of 'y' defaults to 'int'"},
		{"int f() { return 0; } int f(void);", "wwwww", "prototype for 'f' follows non-prototype definition"},
		{"int f(x) float x; { return x; } int f(float);", "EEEEE", "conflicting types for 'f'"},
		{"int f(x) int x; { return x; } int f(int, ...);", "EEEEE", "conflicting types for 'f'"},
		{"int f(x) int x; { return x; } int f(long);", "EEEEE", "prototype for 'f' declares argument 1 with incompatible type"},
		{"int f(x) unsigned short x; { return x; } int f(unsigned);", "EEEEE", "prototype for 'f' declares argument 1 with incompatible type"},
		{"int f(x) int x; { return x; } int f(int, int);", "EEEEE", "prototype for 'f' declares more arguments than previous old-style definition"},
		{"int f(x, y) int x, y; { return x; } int f(int);", "EEEEE", "prototype for 'f' declares fewer arguments than previous old-style definition"},
		{"int f() { return 0; } int f(int);", "EEEEE", "prototype for 'f' declares more arguments than previous old-style definition"},
		{"int f(a, b) int a; long b; { return a; } int f(int, long); int g(void) { return f(1); }", "EEEEE", "'f' expects 2 args, got 1"},

		// declarations without a prototype, as before
		{"int f(); int f(int, ...);", "EEEEE", "conflicting types for 'f'"},
		{"int f(); int f(float);", "EEEEE", "conflicting types for 'f'"},
		{"int f(); int f(char);", "EEEEE", "conflicting types for 'f'"},
	})
}
