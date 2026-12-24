package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// staticCases are translation units with what gcc 13 says of each about a
// function with internal linkage that is used and not defined, as
// "line: text": the line is that of the last declaration.
var staticCases = []struct {
	src  string
	want []string
}{
	{"static int f(void);\nint g(void) { return f(); }", []string{"1: 'f' used but never defined"}},
	{"static int f(void);\nint (*g(void))(void) { return f; }", []string{"1: 'f' used but never defined"}},
	{"static int f(void);\nint (*p)(void) = f;", []string{"1: 'f' used but never defined"}},
	{"static int f(void);\nint (*t[])(void) = { 0, &f };", []string{"1: 'f' used but never defined"}},
	{"static int f(void);\nstatic int f(void);\nint f(void);\nint g(void) { return f(); }", []string{"3: 'f' used but never defined"}},
	{"static int f(void);\nint g(void) {\n\textern int f(void);\n\treturn f();\n}", []string{"3: 'f' used but never defined"}},
	{"static inline int f(void);\nint g(void) { return f(); }", []string{"1: 'f' used but never defined"}},
	{"static void f(void);\nstatic void h(void);\nvoid g(void) { if (0) f(); while (0) h(); }", []string{"1: 'f' used but never defined", "2: 'h' used but never defined"}},
	{"static int f(void);\nint g(int c) { return c ? 1 : f(); }\nint h(void) { return 0 && f(); }", []string{"1: 'f' used but never defined"}},
	{"static int f(void);\nstatic int h(void) { return f(); }", []string{"1: 'f' used but never defined"}},
	{"#define CALL() f()\nstatic int f(void);\nint g(void) { return CALL(); }", []string{"2: 'f' used but never defined"}},
	// the operand and the associations of _Generic, and what a builtin drops
	{"static int f(void);\nint g(void) { return __extension__ _Generic(f(), int: 1, default: 2); }", []string{"1: 'f' used but never defined"}},
	{"static int f(void);\nstatic int h(void);\nint g(void) { return __extension__ _Generic(1, int: f(), default: h()); }", []string{"1: 'f' used but never defined", "2: 'h' used but never defined"}},
	{"static int f(void);\nint g(void) { return __builtin_constant_p(f()); }", []string{"1: 'f' used but never defined"}},
	{"static int f(void);\nint g(void) { return __builtin_choose_expr(1, 1, f()); }", []string{"1: 'f' used but never defined"}},
	// no use: the operand of sizeof, typeof and _Alignof
	{"static int f(void);", nil},
	{"static int f(void);\nint g(void) { return sizeof(f()) + sizeof f() + __alignof__(f()); }", nil},
	{"static int f(void);\n__typeof__(f()) x;\nint g(void) { __typeof__(f() + 1) y = 0; return y + sizeof(__typeof__(f())); }", nil},
	{"static int f(void);\nint g(void) { return sizeof(__extension__ _Generic(1, int: f())) + sizeof(f() + sizeof(f())); }", nil},
	{"static int f(void);\nstatic int h(void);\nint g(void) { return sizeof(f()) + h() + sizeof(f()); }", []string{"2: 'h' used but never defined"}},
	// another thing of the name
	{"static int f(void);\nint g(void) { int f = 1; return f; }", nil},
	{"static int f(void);\nint g(int f) { return f; }", nil},
	{"static int f(void);\nint g(void) { { int f = 1; f++; } return 0; }\nint h(int (*f)(void)) { return f(); }", nil},
	{"static int f(void);\nint g(void) { enum { f = 2 }; return f; }\nint h(void) { typedef int f; return (f)1; }", nil},
	// defined
	{"static int f(void);\nint g(void) { return f(); }\nstatic int f(void) { return 1; }", nil},
	{"static int f(void) { return 1; }\nstatic int f(void);\nint g(void) { return f(); }", nil},
	{"int t(void) { return 0; }\nstatic int f(void) __attribute__((alias(\"t\")));\nint g(void) { return f(); }", nil},
	// external linkage: the linker's
	{"int f(void);\nextern int e(void);\nint g(void) { return f() + e(); }", nil},
}

// staticSizes are more of them, with arrays of variable length, which C90
// does not have: the size of one is evaluated where sizeof has it, and not where
// _Alignof has it.
var staticSizes = []struct {
	src  string
	want []string
}{
	{"static int f(void);\nint g(void) { return sizeof(int[f()]) + sizeof(int[sizeof(f())]); }", []string{"1: 'f' used but never defined"}},
	{"static int f(void);\nint g(void) { int a[f()]; return sizeof a; }", []string{"1: 'f' used but never defined"}},
	{"static int f(void);\nint g(void) { return __alignof__(int[f()]) + _Alignof(int[f()]); }", nil},
}

// TestStaticUsedUndefined: a function with internal linkage that is used and
// never defined is reported as gcc 13 reports it.
func TestStaticUsedUndefined(t *testing.T) {
	for _, tt := range staticCases {
		saidInModes(t, "", tt.src, tt.want)
		saidInModes(t, "-std=gnu89", tt.src, tt.want)
	}
	for _, tt := range staticSizes {
		saidInModes(t, "", tt.src, tt.want)
	}
}

// TestStaticUsedUndefinedSystemHeader: it is said of a system header's
// function too, by itself or through the header's macro, and is an error with
// -pedantic-errors: gcc says it when the file ends.
func TestStaticUsedUndefinedSystemHeader(t *testing.T) {
	dir := tree(t, map[string]string{
		"sys/u.h": "static int direct(void);\nstatic int through(void);\n#define THROUGH() through()\nstatic int unused(void);\n",
		"t.c":     "#include <u.h>\nint g(void) { return direct() + THROUGH(); }\n",
	})
	for _, cc := range []string{driverBin(t), "gcc"} {
		if cc == "gcc" && !checkGcc() {
			continue
		}
		for _, tt := range []struct {
			opts  string
			fails bool
			said  int
		}{
			{"-isystem sys", false, 2},
			{"-isystem sys -pedantic-errors", true, 2},
			{"-isystem sys -Werror", true, 2},
			{"-isystem sys -w", false, 0},
		} {
			r := runIn(t, dir, cc, append(strings.Fields(tt.opts), "-c", "-o", os.DevNull, "t.c")...)
			if said := strings.Count(r.stderr, "used but never defined"); (r.status != 0) != tt.fails || said != tt.said {
				t.Errorf("%s %s: status %d, said it %d times, want %d:\n%s", filepath.Base(cc), tt.opts, r.status, said, tt.said, r.stderr)
			}
		}
	}
}

// TestStaticUsedUndefinedProgram: nothing is said of
// testdata/oldc/static_undefined.c, which TestOldCPrograms runs: its
// functions without a definition are in the operands of sizeof, typeof and
// _Alignof.
func TestStaticUsedUndefinedProgram(t *testing.T) {
	for _, cc := range []string{driverBin(t), "gcc"} {
		if cc == "gcc" && !checkGcc() {
			continue
		}
		r := runIn(t, filepath.Join("testdata", "oldc"), cc, "-c", "-o", os.DevNull, "static_undefined.c")
		if r.status != 0 || r.stderr != "" {
			t.Errorf("%s: status %d:\n%s", filepath.Base(cc), r.status, r.stderr)
		}
	}
}
