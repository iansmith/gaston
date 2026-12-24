package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The tests of oldc.go. The reference is gcc 13: the expected outputs come
// from it (testdata/oldc/mkwant.sh), and with GASTON_CHECK_GCC set the tests
// run it again and compare.

// oldCPrograms are the programs of testdata/oldc, each with the output and the
// exit status that gcc's build of it has.
var oldCPrograms = []string{
	"typeof_names", "typeof_string",
	"escape_range",
	"dollar_ucn",
	"knr_define",
	"knr_promote",
	"knr_proto",
	"knr_main",
	"noproto_call",
	"implicit_int",
	"implicit_func",
	"return_form",
	"old_init",
	"endif_label",
	"extra_tokens",
	"redefine",
	"backslash_eof",
	"ident",
	"assertion",
	"trigraph",
	"multichar",
	"empty_decl",
	"gnu_syntax",
	"inline_c99",
	"binary_constant",
	"static_undefined",
	"pragma_symbol",
	"main_forms",
	"pragma_poison",
	"gnu_inline_override",
	"implicit_void",
	"struct_no_semicolon",
	"big_constant",
	"pragma_extname_macro",
	"unnamed_param",
	"decimal_int128",
	"file_name_macro",
	"c90_slashes",
	"va_opt",
}

// oldCProgramOptions are the options that some of them are compiled with, by
// gaston and by gcc.
var oldCProgramOptions = map[string][]string{
	"trigraph":            {"-trigraphs"},
	"gnu_inline_override": {"-fgnu89-inline"},
	"c90_slashes":         {"-std=c89"},
	"dollar_ucn":          {"-std=c89"},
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
			opts := oldCProgramOptions[name]
			trigraphsOption, gnu89Inline = slices.Contains(opts, "-trigraphs"), slices.Contains(opts, "-fgnu89-inline")
			if slices.Contains(opts, "-std=c89") {
				cStd, _ = parseCStandard("c89")
			}
			_, err = quietly(t, func() error { return compileObjPath(src, obj, nil) })
			trigraphsOption, gnu89Inline, cStd = false, false, gnu17
			if err != nil {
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
				if out, err := exec.Command("gcc", append(opts, "-w", "-o", ref, src)...).CombinedOutput(); err != nil {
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
	diags, err := quietly(t, func() error { return compileAsDriver(file, filepath.Join(dir, "t.o")) })
	switch {
	case err != nil:
		return 'E', diags + err.Error()
	case strings.Contains(diags, "warning:"):
		return 'w', diags
	}
	return '.', diags
}

// compileAsDriver is compileObjPath with what the driver gives the lexer to
// know a system header by: the line markers, and the directory of the C
// library as a system directory. What GCC says of "long long" in C90 depends
// on it: <stddef.h> has the type.
func compileAsDriver(srcPath, outPath string) error {
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return err
	}
	pp := newPreprocessor(nil, nil)
	pp.lineMarkers, pp.systemFrom = true, 0
	src, err := pp.Preprocess(string(raw), srcPath)
	if err != nil {
		return fmt.Errorf("preprocess %s: %w", srcPath, err)
	}
	lex := newLexer(src, srcPath)
	yyParse(lex)
	switch {
	case lex.errors > 0:
		return fmt.Errorf("%s: %d parse error(s)", srcPath, lex.errors)
	case lex.result == nil:
		return fmt.Errorf("%s: empty program", srcPath)
	}
	if err := semCheck(lex.result, false); err != nil {
		return fmt.Errorf("%s: %w", srcPath, err)
	}
	return genObjectFile(genIR(lex.result), outPath)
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

// TestImplicitInt: a declaration without a type specifier declares an int.
// From C99 on gcc warns, and rejects it with -pedantic-errors.
func TestImplicitInt(t *testing.T) {
	checkOldC(t, []oldCCase{
		// specifiers without a type
		{"static x;", "ww.E.", "type defaults to 'int' in declaration of 'x'"},
		{"const y = 1;", "ww.E.", "type defaults to 'int' in declaration of 'y'"},
		{"extern x; volatile y; const *p; const a[2] = {1, 2};", "ww.E.", "type defaults to 'int' in declaration of 'x'"},
		{"static *x;", "ww.E.", "type defaults to 'int' in declaration of 'x'"},
		{"static x$ = 1;", "ww.EE", "type defaults to 'int' in declaration of 'x$'"},
		{"int g(const $x) { return $x; }", "ww.EE", "type defaults to 'int' in declaration of '$x'"},
		{"static * __attribute__((unused)) x;", "ww.E.", "type defaults to 'int' in declaration of 'x'"},
		{"static (*const (x)), y;", "ww.E.", "type defaults to 'int' in declaration of 'x'"},
		{"static x, *y, z[2];", "ww.E.", "type defaults to 'int' in declaration of 'x'"},
		{"static f(), g();", "ww.E.", "type defaults to 'int' in declaration of 'f'"},
		{"extern f(); static g() { return f(); } inline h() { return 1; }", "ww.E.", "type defaults to 'int'"},
		{"static inline f(void) { return 0; }", "ww.E.", "return type defaults to 'int'"},
		{"typedef T; typedef *P; T v; P q;", "ww.E.", "type defaults to 'int' in declaration of 'T'"},
		{"void g(void) { register i; i = 0; }", "ww.E.", "type defaults to 'int' in declaration of 'i'"},
		{"void g(void) { auto i; i = 0; }", "ww.E.", "type defaults to 'int' in declaration of 'i'"},
		{"void g(void) { static x; extern y; const z = 1; volatile w; x = y = w = z; }", "ww.E.", "type defaults to 'int' in declaration of 'x'"},
		{"void g(void) { const *p; const a[2] = {1, 2}; p = a; }", "ww.E.", "type defaults to 'int' in declaration"},
		{"int g(const a) { return a; }", "ww.E.", "type defaults to 'int' in declaration of 'a'"},
		{"void g(register a) { }", "ww.E.", "type defaults to 'int' in declaration of 'a'"},
		{"int g(const *p, volatile a[]) { return *p + a[0]; }", "ww.E.", "type defaults to 'int' in declaration"},
		{"void g(const);", "ww.E.", "type defaults to 'int' in type name"},
		{"void g(const, volatile *);", "ww.E.", "type defaults to 'int' in type name"},
		{"int g(void) { return sizeof(const); }", "ww.E.", "type defaults to 'int' in type name"},
		{"int g(void) { return sizeof(const *) + sizeof(volatile[3]); }", "ww.E.", "type defaults to 'int'"},
		{"int g(void) { return (unsigned)1 + (const)2; }", "ww.E.", "type defaults to 'int' in type name"},
		{"struct s { const m; volatile *n; const : 3; };", "ww.E.", "type defaults to 'int' in declaration of 'm'"},
		{"union u { const m; };", "ww.E.", "type defaults to 'int' in declaration of 'm'"},
		// a type specifier is there
		{"unsigned x; long y; short z; signed w;", ".....", ""},
		{"long const x; const long y;", ".....", ""},
		{"enum e { A }; const enum e x;", ".....", ""},

		// function definitions without specifiers
		{"f() { return 0; }", "ww.E.", "return type defaults to 'int'"},
		{"main() { return 0; }", "ww.E.", "return type defaults to 'int'"},
		{"f(void) { return 1; } int g(void) { return f(); }", "ww.E.", "return type defaults to 'int'"},
		{"f(int a, long b) { return a; }", "ww.E.", "return type defaults to 'int'"},
		{"*f(a) int *a; { return a; }", "ww.E.", "return type defaults to 'int'"},
		{"(f)(a) int a; { return a; }", "ww.E.", "return type defaults to 'int'"},
		{"(*f(a))() char a; { return 0; }", "ww.E.", "return type defaults to 'int'"},
		{"f(a, b) { return a + b; }", "ww.E.", "return type defaults to 'int'"},
		{"f(a) char a; { return a; }", "ww.E.", "return type defaults to 'int'"},
		{"f(a, b) int a, b; { return a; } g() { return f(1, 2); }", "ww.E.", "return type defaults to 'int'"},
		{"main(argc, argv) char **argv; { return argc; }", "ww.E.", "return type defaults to 'int'"},
		{"static f() { return 1; } f();", "wwwEE", "type defaults to 'int' in declaration of 'f'"},
		// a name where a type must stand is not a declarator without specifiers
		{"size_t x;", "EEEEE", "unknown type name 'size_t'"},
		{"x$ y;", "EEEEE", "unknown type name 'x$'"},
		{"foo_t *g(void);", "EEEEE", "unknown type name 'foo_t'"},
		{"int f(void) { return 0; } x y;", "EEEEE", "unknown type name 'x'"},
		{"f() { return 1; } static f();", "EEEEE", "static declaration of 'f' follows non-static declaration"},

		// declarations without specifiers, which only file scope has
		{"x;", "wwwEE", "data definition has no type or storage class"},
		{"f();", "wwwEE", "data definition has no type or storage class"},
		{"(*fp)();", "wwwEE", "data definition has no type or storage class"},
		{"extern x; *p; a[3];", "wwwEE", "type defaults to 'int' in declaration of 'x'"},
		{"x = 1; y[2] = {1, 2}; *p = &x;", "wwwEE", "data definition has no type or storage class"},
		{"x, y; f(), *g();", "wwwEE", "data definition has no type or storage class"},
		{"x[] = {1, 2, 3}; (*fp)() = 0; f(), g(a) int a; { return a; }", "EEEEE", ""},
		{"f(a, b);", "wwwEE", "parameter names (without types) in function declaration"},
		{"x; x; int x;", "wwwEE", "data definition has no type or storage class"},
		{"int x; x; x = 3;", "wwwEE", "data definition has no type or storage class"},
		{"extern x; int x = 2; x;", "wwwEE", "type defaults to 'int' in declaration of 'x'"},
		{"f(); int f(void);", "wwwEE", "data definition has no type or storage class"},
		{"x; long x;", "EEEEE", "conflicting types for 'x'"},
		{"f(); long f(void);", "EEEEE", "conflicting types for 'f'"},
		{"x = 1; x = 2;", "EEEEE", "redeclaration of global 'x'"},
		{"void g(void) { x; }", "EEEEE", "undefined variable 'x'"},
		{"struct s { m; };", "EEEEE", "syntax error"},

		// storage classes keep their constraints
		{"auto x;", "EEEEE", "file-scope declaration of 'x' specifies 'auto'"},
		{"register x;", "EEEEE", "file-scope declaration of 'x' specifies 'register'"},
		{"void g(auto a) { }", "EEEEE", "storage class specified for a parameter"},
		{"int g(void) { return (static)2; }", "EEEEE", "storage class specified in a type name"},
		{"int g(void) { return sizeof(register); }", "EEEEE", "storage class specified in a type name"},
		{"struct s { register x; };", "EEEEE", "storage class specified for a member"},
		{"int g(void) { static f(); return f(); }", "EEEEE", "invalid storage class for function 'f'"},
		{"void g(void) { register i; int *p = &i; }", "EEEEE", "address of register variable 'i'"},
	})
}

// TestReturnForms: "return;" in a function that returns a value, which C99
// removed, and "return e;" in one that returns void, which no standard has:
// gcc 13 compiles both, with a warning.
func TestReturnForms(t *testing.T) {
	checkOldC(t, []oldCCase{
		{`int f(void) { return; }`, "ww.E.", "'return' with no value, in function returning non-void"},
		{`int f(int x) { if (x) return; return 1; }`, "ww.E.", "'return' with no value, in function returning non-void"},
		{`f() { return; }`, "ww.E.", "return type defaults to 'int'"},
		{`static f(x) { if (x) return; return 1; }`, "ww.E.", "return type defaults to 'int'"},
		{`main() { return; }`, "ww.E.", "return type defaults to 'int'"},
		{`char *f(void) { return; }`, "ww.E.", "'return' with no value, in function returning non-void"},
		{`double f(void) { return; }`, "ww.E.", "'return' with no value, in function returning non-void"},
		{`struct s { int a; } f(void) { return; }`, "ww.E.", "'return' with no value, in function returning non-void"},
		{`void f(void) { return 1; }`, "wwwEE", "'return' with a value, in function returning void"},
		{`void f(int x) { return x + 1; }`, "wwwEE", "'return' with a value, in function returning void"},
		{`void f(void) { return (void)0; }`, "...EE", "ISO C forbids 'return' with expression, in function returning void"},
		{`void g(void); void f(void) { return g(); }`, "...EE", "ISO C forbids 'return' with expression, in function returning void"},
		{`void f(void) { return "a"; }`, "wwwEE", "'return' with a value, in function returning void"},
		{`struct s { int a; } v; void f(void) { return v; }`, "wwwEE", "'return' with a value, in function returning void"},
		{`void f(void) { return; }`, ".....", ""},
		{`int f(void) { }`, ".....", ""},
		{`int g(void); int f(void) { return (void)g(); }`, "EEEEE", "in function 'f': return value: void cannot be converted to a scalar"},
		{`void g(void); int f(void) { return g(); }`, "EEEEE", "in function 'f': return value: void cannot be converted to a scalar"},
		{`void f(x) { return x; }`, "wwwEE", "type of 'x' defaults to 'int'"},
		{`int f(int x) { switch (x) { case 1: return; default: return 2; } }`, "ww.E.", "'return' with no value, in function returning non-void"},
		{`void f(void) { return 1, 2; }`, "wwwEE", "'return' with a value, in function returning void"},
		{`void f(int *p) { return *p = 1; }`, "wwwEE", "'return' with a value, in function returning void"},
		{`void f(void) { return (void)1, (void)2; }`, "...EE", "ISO C forbids 'return' with expression, in function returning void"},
		{`typedef void V; V f(void) { return 1; }`, "wwwEE", "'return' with a value, in function returning void"},
		{`typedef int I; I f(void) { return; }`, "ww.E.", "'return' with no value, in function returning non-void"},
		{`void f(void) { for (;;) return; }`, ".....", ""},
		{`int f(int x) { return x; }`, ".....", ""},
	})
}

// TestOldDesignators: "member: value" and "[index] value", the designated
// initializers of GNU C before C99. gcc 13 takes them without a word, and
// rejects them with -pedantic-errors.
func TestOldDesignators(t *testing.T) {
	checkOldC(t, []oldCCase{
		{`struct s { int a, b; } v = { a: 1, b: 2 };`, "...EE", "obsolete use of designated initializer with ':'"},
		{`struct s { int a, b; } v = { b: 2 };`, "...EE", "obsolete use of designated initializer with ':'"},
		{`struct s { int a; struct { int x, y; } in; } v = { in: { y: 3 } };`, "...EE", "obsolete use of designated initializer with ':'"},
		{`union u { double d; int i[2]; } v = { d: -0.25 };`, "...EE", "obsolete use of designated initializer with ':'"},
		{`int a[3] = { [1] 5 };`, "...EE", "obsolete use of designated initializer without '='"},
		{`int a[4] = { [1 ... 2] 5 };`, "...EE", "obsolete use of designated initializer without '='"}, // with GNU C's range
		{`int a[3] = { [0] 1, [2] 3 };`, "...EE", "obsolete use of designated initializer without '='"},
		{`struct s { int a[3]; int c[3]; } v = { c: {1, 2, 3} };`, "...EE", "obsolete use of designated initializer with ':'"},
		{`struct s { int a, b; } v = { .a 1 };`, "EEEEE", "expected '=' before the initializer"},
		{`struct s { int a[2]; } v = { .a[0] 1 };`, "EEEEE", "expected '=' before the initializer"},
		{`int a[2][2] = { [0][1] 5 };`, "EEEEE", "expected '=' before the initializer"},
		{`int a[2][2] = { [0] {1, 2} };`, "...EE", "obsolete use of designated initializer without '='"},
		{`struct s { int a, b; }; int f(void) { struct s v = { a: 1, b: 2 }; return v.a; }`, "...EE", "obsolete use of designated initializer with ':'"},
		{`struct s { int a, b; }; int f(void) { return ((struct s){ b: 0, a: 4 }).a; }`, "...EE", "obsolete use of designated initializer with ':'"},
		{`struct s { int a, b; } v = { a: 1, .b = 2 };`, "...EE", "obsolete use of designated initializer with ':'"},
		{`struct s { int a, b; } v = { c: 1 };`, "EEEEE", "struct has no field 'c'"},
		{`struct s { int a, b; } v = { a : };`, "EEEEE", "syntax error"},
		{`typedef int T; struct s { int T; } v = { T: 1 };`, "...EE", "obsolete use of designated initializer with ':'"},
		{`struct s { int a, b; } v = { a: 1, 2 };`, "...EE", "obsolete use of designated initializer with ':'"},
		{`int a[3] = { [1] 5, 6 };`, "...EE", "obsolete use of designated initializer without '='"},
		{`char *n[] = { [1] "one", [0] "zero" };`, "...EE", "obsolete use of designated initializer without '='"},
		{`struct s { int a; } v[2] = { [1] { a: 2 } };`, "...EE", "obsolete use of designated initializer with ':'"},
		{`int f(int n) { int a[] = { [2] n }; return a[2]; }`, "...EE", "obsolete use of designated initializer without '='"},
		{`int a[2] = { [5] 1 };`, "EEEEE", "array index 5 out of bounds (size 2)"},
		{`struct s { int a, b; } v = { a = 1 };`, "EEEEE", "undefined variable 'a'"},
	})
}

// TestEndifLabels: tokens after #else and #endif, with which old programs
// name the condition. gcc 13 ignores them with a warning in every mode, and
// rejects them with -pedantic-errors, unless the group around is skipped.
func TestEndifLabels(t *testing.T) {
	const msg = "extra tokens at end of #endif directive"
	checkOldC(t, []oldCCase{
		{"#ifdef A\n#endif A\nint x;", "wwwEE", msg},
		{"#ifndef A\n#define A\n#endif /* A */ A\nint x;", "wwwEE", msg},
		{"#if 1\n#endif !A\nint x;", "wwwEE", msg},
		{"#if 1\n#endif \"a\"\nint x;", "wwwEE", msg},
		{"#ifdef A\n#else A\n#endif\nint x;", "wwwEE", "extra tokens at end of #else directive"},
		{"#if 0\nint y;\n#else not 0\nint x;\n#endif", "wwwEE", "extra tokens at end of #else directive"},
		{"#if 0\n#else\n#ifdef A\n#else A\n#endif A\n#endif\nint x;", "wwwEE", "extra tokens at end of #else directive"},
		// nothing but comments, or a group that is skipped
		{"#ifdef A\n#else /* A */\n#endif /* A */ /* B */\nint x;", ".....", ""},
		{"#if 0\n#ifdef A\n#else A\n#endif A\n#endif\nint x;", ".....", ""},
		{"#if 1\n#else\n#if 1\n#else B\n#endif B\n#endif\nint x;", ".....", ""},
	})
	// The tokens are ignored: the groups are chosen as without them.
	got, diags := ppFiles(t, map[string]string{"a.c": "#define A 1\n#ifdef A\na\n#else junk\nb\n#endif junk\n#undef A\nA\n"})
	want := "a.c:4: warning: extra tokens at end of #else directive\na.c:6: warning: extra tokens at end of #endif directive\n"
	if got != "a A" || diags != want {
		t.Errorf("got %q and\n%swant \"a A\" and\n%s", got, diags, want)
	}
}

// TestMultiCharConstants: 'ab' is an int with eight bits of each character,
// and gcc 13 warns of it with -Wmultichar, which is on. More than four
// characters, or more than one after an encoding prefix, are too long, a
// warning that has no name. Neither is of ISO C's concern.
func TestMultiCharConstants(t *testing.T) {
	checkOldC(t, []oldCCase{
		{"int a = 'ab';", "wwwww", "multi-character character constant"},
		{"int a = 'abcd';", "wwwww", "multi-character character constant"},
		{"int a = '\\0a';", "wwwww", "multi-character character constant"},
		{"int a = 'abcde';", "wwwww", "character constant too long for its type"},
		{"int a = L'ab';", "wwwww", "character constant too long for its type"},
		{"#if 'ab'\n#endif\nint x;", "wwwww", "multi-character character constant"},
		{"#if 'abcde' || L'ab'\n#endif\nint x;", "wwwww", "character constant too long for its type"},
		{"#if 0 && 'ab'\n#endif\nint x;", "wwwww", "multi-character character constant"},
		// not where no value is asked for
		{"#if 1\n#elif 'ab'\nint a = 'ab';\n#endif\n#define M 'ab'\n#define S(x) #x\nchar *s = S('ab');", ".....", ""},
		{"int a = 'a', b = L'a', c = '\\'', d = '\\377', e = '\"';", ".....", ""},
		// the values: an array of -1 elements is an error
		{"typedef char t['ab' == 24930 && 'abcd' == 1633837924 && 'a\\0' == 24832 ? 1 : -1];", "wwwww", "multi-character"},
		{"typedef char t['\\377\\377' == 65535 && '\\377\\377\\377\\377' == -1 && '\\200abc' < 0 ? 1 : -1];", "wwwww", "multi-character"},
		{"typedef char t['abcdef' == 1667523942 && L'ab' == 'b' && sizeof 'ab' == sizeof(int) ? 1 : -1];", "wwwww", "character constant too long"},
		{"#if 'ab' != 24930 || '\\377\\377\\377\\377' != -1 || 'abcdef' != 1667523942 || L'ab' != 'b'\n#error no\n#endif\nint x;", "wwwww", "multi-character"},
		{"typedef char t['ab' == 24931 ? 1 : -1];", "EEEEE", "multi-character"},
		// what is no constant
		{"int a = '';", "EEEEE", "empty character constant"},
		{"#if ''\n#endif\nint x;", "EEEEE", "empty character constant"},
	})
}

// TestEmptyDeclarations: a declaration without declarators that declares no
// tag either. To gcc 13 a useless type is a warning, and an error with
// -pedantic-errors; a useless storage class or qualifier is only a warning.
func TestEmptyDeclarations(t *testing.T) {
	checkOldC(t, []oldCCase{
		{"int;", "wwwEE", "useless type name in empty declaration"},
		{"typedef int T; T;", "wwwEE", "useless type name in empty declaration"},
		{"long;\nunsigned;", "wwwEE", "useless type name in empty declaration"},
		{"static int;", "wwwEE", "useless type name in empty declaration"},
		{"const int;", "wwwEE", "useless type name in empty declaration"},
		{"typedef struct s { int a; } S; S;", "wwwEE", "useless type name in empty declaration"},
		{"void f(void) { int; }", "wwwEE", "useless type name in empty declaration"},
		{"const;", "wwwEE", "useless type qualifier in empty declaration"},
		{"static;", "wwwEE", "useless storage class specifier in empty declaration"},
		{"inline;", "EEEEE", "'inline' in empty declaration"},
		{"_Noreturn;", "EEEEE", "'_Noreturn' in empty declaration"},
		// with a tag
		{"struct s; struct s { int a; }; struct s; union u; enum { A }; enum e { B };", ".....", ""},
		{"struct { int a; };", "wwwEE", "unnamed struct/union that defines no instances"},
		{"union { int a; };", "wwwEE", "unnamed struct/union that defines no instances"},
		{"static struct s { int a; };", "wwwww", "useless storage class specifier in empty declaration"},
		{"typedef struct s { int a; };", "wwwww", "useless storage class specifier in empty declaration"},
		{"const struct s { int a; };", "wwwww", "useless type qualifier in empty declaration"},
		{"static struct s;", "wwwww", "useless storage class specifier in empty declaration"},
		{"struct s { int a; }; static struct s;", "wwwEE", "empty declaration with storage class specifier does not redeclare tag"},
		{"struct s { int a; }; const struct s;", "wwwEE", "empty declaration with type qualifier does not redeclare tag"},
		{"enum e { A }; enum e;", "...EE", "empty declaration of 'enum' type does not redeclare tag"},
		{"register struct s { int a; };", "EEEEE", "'register' in file-scope empty declaration"},
		{"void f(void) { } register struct s { int a; };", "EEEEE", "'register' in file-scope empty declaration"},
		{"void f(void) { } auto struct s { int a; };", "EEEEE", "'auto' in file-scope empty declaration"},
		{"void f(void) { register struct s { int a; }; }", "wwwww", "useless storage class specifier in empty declaration"},
		// as a member; it is no member, as the size shows
		{"struct s { int a; int; };", "wwwEE", "declaration does not declare anything"},
		{"struct s { int a; const int; };", "wwwEE", "declaration does not declare anything"},
		{"struct s { int a; }; struct t { struct s; int d; };\ntypedef char c[sizeof(struct t) == sizeof(int) ? 1 : -1];", "wwwEE", "declaration does not declare anything"},
		{"struct s { struct t { int a; }; int b; };\ntypedef char c[sizeof(struct s) == sizeof(int) ? 1 : -1];", "wwwEE", "declaration does not declare anything"},
		{"typedef int T; struct s { int a; T; };", "wwwEE", "declaration does not declare anything"},
	})
}

// TestReturnTypeDefaults: in a function definition the missing type is the
// return type's, to gcc 13, whatever comes before the declarator; in a
// declaration it is the type of what is declared.
func TestReturnTypeDefaults(t *testing.T) {
	checkOldC(t, []oldCCase{
		{"static f() { return 0; }\nint g(void) { return f(); }", "ww.E.", "return type defaults to 'int'"},
		{"static f(a) int a; { return a; }\nint g(void) { return f(1); }", "ww.E.", "return type defaults to 'int'"},
		{"const f(void) { return 0; }", "ww.E.", "return type defaults to 'int'"},
		{"static *f(void) { return 0; }\nint g(void) { return f() == 0; }", "ww.E.", "return type defaults to 'int'"},
		{"static * const f(a) int a; { return 0; }\nint g(void) { return f(1) == 0; }", "ww.E.", "return type defaults to 'int'"},
		{"static (*f(void))(void) { return 0; }\nint g(void) { return f() == 0; }", "ww.E.", "return type defaults to 'int'"},
		{"static\nf(void)\n{ return 0; }\nint g(void) { return f(); }", "ww.E.", "return type defaults to 'int'"},
		{"static f();\nint g(void) { return f(); }\nstatic int f() { return 1; }", "ww.E.", "type defaults to 'int' in declaration of 'f'"},
		{"extern f() __attribute__((unused));", "ww.E.", "type defaults to 'int' in declaration of 'f'"},
		{"extern f(), g();", "ww.E.", "type defaults to 'int' in declaration of 'f'"},
		{"static x[2] = { 1, 2 };\nint g(void) { return x[0]; }", "ww.E.", "type defaults to 'int' in declaration of 'x'"},
		{"static (*p)(void);\nint g(void) { return p == 0; }", "ww.E.", "type defaults to 'int' in declaration"},
	})
}

// TestImplicitIntKeepsVoid: a definition without a type specifier of a
// function declared to return void defines that function, with gcc's
// "conflicting types", a warning that -pedantic-errors makes an error. Nothing
// else that conflicts is let through.
func TestImplicitIntKeepsVoid(t *testing.T) {
	const conflict = "conflicting types for 'foo'"
	for _, tt := range []struct {
		src  string
		line int
	}{
		{"static void foo();\nfoo() { }", 2},
		{"static void foo(void);\nstatic foo(void) { }", 2},
		{"void foo();\nint g(void) { foo(); return 0; }\nfoo() { }", 3},
		{"typedef void V;\nV foo();\nfoo() { }", 3},
		{"void foo(int);\nfoo(a) int a; { }", 2},
		{"void foo(int, char *);\nextern foo(int a, char *p) { }", 2},
		{"void foo();\nconst foo() { }", 2},
		{"void foo();\n__extension__ foo() { }", 2},
		{"void foo();\ninline foo() { }", 2},
	} {
		saidInModes(t, "-std=gnu89", tt.src, []string{fmt.Sprintf("%d: %s", tt.line, conflict)})
	}
	saidInModes(t, "-Wno-implicit-int", "static void foo();\nfoo() { }", []string{"2: " + conflict})
	saidInModes(t, "-std=gnu89", "static void foo();\nvoid foo() { }\nstatic bar() { return 0; }\nint use(void) { foo(); return bar(); }", nil)

	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, src := range []string{
		"void foo();\nfoo();",
		"void foo();\nextern foo();",
		"void foo() { }\nfoo() { }",
		"static char foo();\nfoo() { return 0; }",
		"void *foo();\nfoo() { return 0; }",
		"void foo();\n*foo() { return 0; }",
		"void foo();\nint foo() { return 0; }",
	} {
		dir := tree(t, map[string]string{"t.c": src + "\n"})
		for _, cc := range compilers {
			if r := runIn(t, dir, cc, "-std=gnu89", "-c", "-o", os.DevNull, "t.c"); r.status == 0 || !strings.Contains(r.stderr, "foo") {
				t.Errorf("%s: %q: status %d:\n%s", filepath.Base(cc), src, r.status, r.stderr)
			}
		}
	}
	// The function keeps the linkage of its declaration.
	if _, err := exec.LookPath("nm"); err == nil {
		for src, want := range map[string]string{"static void foo();\nvoid g(void) { foo(); }\nfoo() { }\n": "foo:t g:T", "void foo();\nfoo() { }\n": "foo:T"} {
			for _, cc := range compilers {
				if got := symbolsOf(t, cc, src); got != want {
					t.Errorf("%s: %q: symbols %s, want %s", filepath.Base(cc), src, got, want)
				}
			}
		}
	}
}

// TestNoSemicolonAtEndOfStruct: the last member of a struct or union may go
// without its ";", with a warning of gcc's that -pedantic-errors makes an
// error, as -Werror does, and that neither __extension__ nor a macro silences.
// In a system header it is not given.
func TestNoSemicolonAtEndOfStruct(t *testing.T) {
	const missing = "no semicolon at end of struct or union"
	const nothing = "declaration does not declare anything"
	for _, tt := range []struct {
		src  string
		want []string
	}{
		{"struct a { int x };", []string{"1: " + missing}},
		{"struct b { int x; int y\n};", []string{"2: " + missing}},
		{"union u { int x; char c[4] };", []string{"1: " + missing}},
		{"struct c { int x : 3 };", []string{"1: " + missing}},
		{"struct d { struct { int i } in;\nint z };", []string{"1: " + missing, "2: " + missing}},
		{"struct e { int x, y };", []string{"1: " + missing}},
		{"struct f { int x __attribute__((unused)) };", []string{"1: " + missing}},
		{"struct a { int x; };\nstruct g { int y; struct a };", []string{"2: " + nothing, "2: " + missing}},
		{"struct j { int x } v1, v2;", []string{"1: " + missing}},
		{"typedef struct { char *p } T;\nT t;", []string{"1: " + missing}},
		{"int f(void) { struct loc { long l } s = { 1 };\nreturn (int)sizeof(struct { int q }) + (int)s.l; }", []string{"1: " + missing, "2: " + missing}},
		{"__extension__ struct a { int x };\nstruct b { __extension__ int y };", []string{"1: " + missing, "2: " + missing}},
		{"#define M struct m { int z }\nM;", []string{"1: " + missing, "2: note: in expansion of macro 'M'"}},
		{"struct n { int a <: 2 :> %>;", []string{"1: " + missing}},
		{"struct k { int x; };\nenum en { A, B };\nint a[] = { 1, 2 };\nstruct s { int x; struct { int y; }; } v = { 1, { 2 } };", nil},
		// The "}" of an enum with attributes, which is no struct's.
		{"enum __attribute__((packed)) e { A, B };\nenum __attribute__((packed)) e2 { A2, B2 } v;\ntypedef enum __attribute__((packed)) { C, D } T;\nT t = D;", nil},
		{"struct s { enum __attribute__((packed)) { X, Y } f; int g };", []string{"1: " + missing}},
		{"struct t { int g;\nenum __attribute__((packed)) en { P, Q } f\n};\nenum __attribute__((packed)) en w = Q;", []string{"3: " + missing}},
	} {
		saidInModes(t, "", tt.src, tt.want)
	}
	dir := tree(t, map[string]string{"h.h": "struct before { int x };\n#pragma GCC system_header\nstruct sys { int x };\n", "t.c": "#include \"h.h\"\nstruct sys v;\n"})
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, cc := range compilers {
		if status, got := inlineSaidOf(t, dir, cc, "t.c"); status != 0 || !slices.Equal(got, []string{"h.h:1 " + missing}) {
			t.Errorf("%s: a system header: status %d, said %q", filepath.Base(cc), status, got)
		}
		if status, _ := inlineSaidOf(t, dir, cc, "t.c", "-pedantic-errors"); status == 0 {
			t.Errorf("%s -pedantic-errors: the struct before the pragma is accepted", filepath.Base(cc))
		}
	}
}

// TestAttributeOnlyDeclaration: "__attribute__((unused));" declares nothing.
// gcc 13 says "empty declaration" in a file, a block and a struct, a warning
// that -pedantic-errors makes an error, and of a member with -pedantic "ISO C
// forbids member declarations with no members" in its place. The attributes
// of what stands before them, of a label and of a statement are no such
// declaration.
func TestAttributeOnlyDeclaration(t *testing.T) {
	const (
		empty   = "empty declaration"
		members = "ISO C forbids member declarations with no members"
		extra   = "ISO C does not allow extra ';' outside of a function"
	)
	for _, tt := range []struct {
		src  string
		want []string
	}{
		{"__attribute__((unused));", []string{"1: " + empty}},
		{"int v = 1;\n__attribute__((noreturn, unused)) ;\nint w;", []string{"2: " + empty}},
		{"void f(void) { __attribute__((unused)); }", []string{"1: " + empty}},
		{"void k(void) { int a = 1; __attribute__((unused)) ; __attribute((cold));\n(void)a; __attribute__(()); }", []string{"1: " + empty, "1: " + empty, "2: " + empty}},
		{"__extension__ __attribute__((unused));\nint z; __attribute__(());", []string{"1: " + empty, "2: " + empty}},
		{"int f(int x) { switch (x) { case 1: x++; __attribute__((fallthrough)); case 2: x++; } return x; }", nil},
		{"struct s { int a; } __attribute__((packed)); int x __attribute__((unused)); void g(void) __attribute__((noreturn));\n" +
			"int h(int x) { if (x) goto out; x++; out: __attribute__((unused)); return x; }", nil},
	} {
		saidInModes(t, "", tt.src, tt.want)
	}
	dir := tree(t, map[string]string{
		"s.c": "struct s { int a; __attribute__((unused)); };\nunion u { __attribute__((unused)) ; int a; };\n",
		"f.c": "__attribute__((unused)); ;\n;\n",
	})
	for _, cc := range cppCompilers(t) {
		for _, tt := range []struct {
			opts, file string
			fails      bool
			want       []string
		}{
			{"", "s.c", false, []string{"1: " + empty, "2: " + empty}},
			{"-pedantic", "s.c", false, []string{"1: " + members, "2: " + members}},
			{"-pedantic-errors", "s.c", true, []string{"1: " + members, "2: " + members}},
			{"-pedantic -Wno-pedantic", "s.c", false, []string{"1: " + empty, "2: " + empty}},
			{"", "f.c", false, []string{"1: " + empty}},
			{"-pedantic", "f.c", false, []string{"1: " + extra, "1: " + empty, "2: " + extra}},
		} {
			status, got := inlineSaid(t, dir, cc, tt.file, strings.Fields(tt.opts)...)
			if !slices.Equal(got, tt.want) || (status != 0) != tt.fails {
				t.Errorf("%s %s %s: status %d, said %q, want %q", filepath.Base(cc), tt.opts, tt.file, status, got, tt.want)
			}
		}
	}
}
