package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// c23_test.go: C23 as gcc 13 has it with -std=c2x and -std=gnu2x.

// TestC23Programs compiles each program of testdata/c23 with -std=c2x, runs it
// and compares what it prints with its .out file, which is gcc 13's output.
func TestC23Programs(t *testing.T) {
	requireProgRunner(t)
	lib := buildLibgastonc(t)
	sources, err := filepath.Glob("testdata/c23/*.c")
	if err != nil || len(sources) == 0 {
		t.Fatal(sources, err)
	}
	for _, src := range sources {
		name := strings.TrimSuffix(filepath.Base(src), ".c")
		t.Run(name, func(t *testing.T) {
			want, err := os.ReadFile(strings.TrimSuffix(src, ".c") + ".out")
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			obj, bin := filepath.Join(dir, name+".o"), filepath.Join(dir, name)
			cStd, _ = parseCStandard("c2x")
			said, err := quietly(t, func() error { return compileObjPath(src, obj, nil) })
			cStd = gnu17
			if err != nil {
				t.Fatalf("compile: %v\n%s", err, said)
			}
			if err := link(bin, []string{obj, lib}); err != nil {
				t.Fatalf("link: %v", err)
			}
			if got := outputAndStatus(t, progCmd(bin)); got != string(want) {
				t.Errorf("got\n%swant\n%s", got, want)
			}
			if checkGcc() && runsNatively() {
				ref := filepath.Join(dir, name+".gcc")
				if out, err := exec.Command("gcc", "-std=c2x", "-w", "-o", ref, src).CombinedOutput(); err != nil {
					t.Fatalf("gcc: %v\n%s", err, out)
				}
				if got := outputAndStatus(t, exec.Command(ref)); got != string(want) {
					t.Errorf("gcc disagrees with %s.out:\n%s", name, got)
				}
			}
		})
	}
}

// c23Modes are the options that each of c23Forms is compiled with.
var c23Modes = []string{"-std=c2x", "-std=gnu2x -pedantic-errors", "-std=gnu17", "-std=c11 -pedantic-errors"}

// c23Forms are translation units with what becomes of them in c23Modes: '.' is
// compiled, 'E' refused.
var c23Forms = []struct{ src, want string }{
	{"bool b = true; int f(void) { return sizeof(bool) + false; }", "..EE"},
	{"_Static_assert(_Generic(true, bool: 1, default: 0) && _Generic(+true, int: 1));", "..EE"},
	{"#if true && !false\nint x;\n#else\n#error no\n#endif\n#ifdef true\n#error macro\n#endif", "..EE"},
	{"#if true\n#error\n#endif\nint bool, true, false;", "EE.."},
	{"typedef int bool; bool x;", "EE.."},
	{"#include <stdbool.h>\nbool x = true;\n#ifndef __bool_true_false_are_defined\n#error\n#endif", "...."},
	{"#include <stdbool.h>\n#ifdef bool\n#error\n#endif", "..EE"},
	{"int _Bool;", "EEEE"},
	{"typedef int _Bool;", "EEEE"},
	{"unsigned _Bool x;", "EEEE"},
	{"_Bool _Bool x;", "EEEE"},
	{"_Bool _Complex x;", "EEEE"},
	{"void *p = false;", "EEEE"},
	{"void *p = (_Bool)0;", "EEEE"},
	{"void g(int *); void f(_Bool b) { g((_Bool)0); }", "EEEE"},
	{"int *f(void) { return (_Bool)0; }", "EEEE"},
	{"int f(int *p, int n) { return p != (_Bool)0 && (n ? p : (_Bool)0) == (void *)(_Bool)0; }", "...."},
	{"int a = 1'000, b = 0x1'0, c = 0b1'1, d = 0'7; float e = 1.0'0f;", "..EE"},
	{"int a = 1''0;", "EEEE"},
	{"int a = 0x'1;", "EEEE"},
	{"double a = 1'.5;", "EEEE"},
	{"double a = 1.'5;", "EEEE"},
	{"double a = 1'e5;", "EEEE"},
	{"double a = 1e'5;", "EEEE"},
	{"int a = 1'0'u;", "EEEE"},
	{"int a = 1';", "EEEE"},
	{"#if 1'0 != 10\n#error\n#endif\nint i;", "..EE"},
	{"#if 1''0\n#endif\nint i;", "EEEE"},
	{"#define S(x) #x\nconst char *p = S(1'0);", "..EE"},
	{"#define IS(e, T) _Static_assert(_Generic(&(typeof_unqual(e)){0}, T *: 1, default: 0))\n" +
		"const volatile int ci = 1; const int *const cp = 0; _Atomic int at; const struct s { const int m; } cs = {1}; typedef const int CI;\n" +
		"IS(ci, int); IS(cp, const int *); IS(at, int); IS(cs, struct s); IS(cs.m, int); IS(CI, int); IS(const _Atomic long, long); IS(int *const, int *);", "..EE"},
	// The elements of an array keep their qualifiers in gcc 13.
	{"const int a[3]; _Static_assert(_Generic((typeof_unqual(a) *)0, const int (*)[3]: 1, int (*)[3]: 0));", "..EE"},
	{"int f(void); _Static_assert(_Generic((typeof_unqual(f) *)0, int (*)(void): 1));", "..EE"},
	{"const int k = 3; int f(void) { typeof_unqual(k) m = k; return ++m; }", "..EE"},
	{"const int k = 3; int f(void) { typeof(k) m = k; return ++m; }", "EEEE"},
	{"int typeof_unqual;", "EE.."},
	{"_Static_assert(sizeof(typeof_unqual(\"seven c\")) == 8, \"\");", "..EE"},
	{"int f(); int g(void) { return f(1); }", "EE.."},
	{"int f(); int f(int);", "EE.."},
	{"int f(int); int f();", "EE.."},
	{"int (*p)(); void g(void) { p(1); }", "EE.."},
	{"typedef int T(); T f; int g(void) { return f(1); }", "EE.."},
	{"int f() { return 0; } int f(void); int (*p)(void) = f;", "...."},
	{"int f(...); int g(void) { return f() + f(1, 2.0); }", "...."},
	{"typedef int F(...); int (*p)(...); F *q; void g(void) { p = q; }", "...."},
	{"int f(..., int);", "EEEE"},
	{"int f(..., ...);", "EEEE"},
	{"void f(); void f(...);", "EEEE"},
	{"void f(void); void f(...);", "EEEE"},
	{"int f(a) int a; { return a; } int g(void) { return f(1, 2); }", "...."},
	{"#include <stdarg.h>\nint f(int a, ...) { va_list p; va_start(p); va_end(p); return a; }", "..EE"},
	{"int f(int n) { int v[n] = {}, w[2][n] = {}; typedef int T[n]; T x = {}; __typeof__(x) y = {}; return v[0] + w[1][0] + x[0] + y[0]; }", "...."},
	{"int f(int n) { int v[n] = {0}; return v[0]; }", "EEEE"},
	{"int f(int n) { int v[n] = {{}}; return v[0]; }", "EEEE"},
	{"int f(int n) { char v[n] = \"\"; return v[0]; }", "EEEE"},
	{"int f(int n) { static int v[n] = {}; return v[0]; }", "EEEE"},
	{"int f(int n) { return ((int[n]){})[0]; }", "EEEE"},
	{"int *p = nullptr; void (*f)(void) = nullptr; nullptr_t n = nullptr, z = {}, m = 0, v = (void *)0; bool b = nullptr;", "..EE"},
	{"void g(nullptr_t); void h(int *); void f(void) { g(nullptr); g(0); g((void *)0); h(nullptr); }", "..EE"},
	{"void *f(nullptr_t n) { bool b = n; b = (bool)n; return (nullptr_t)0 == n ? n : (void *)n; }", "..EE"},
	{"int f(int *p, nullptr_t n) { return p == n || n != p || n == 0 || nullptr == (void *)0 || !n; }", "..EE"},
	{"int f(nullptr_t n) { if (n) return 1; while (n); for (; n;); return n ? 1 : 2; }", "...."},
	{"int *f(int c, int *p, nullptr_t n) { return c ? p : n; } nullptr_t g(int c, nullptr_t n) { return c ? n : nullptr; }", "..EE"},
	{"int f(int *p) { return p < nullptr; }", "..EE"},
	{"int f(void) { int nullptr_t = 1; return nullptr_t; }", "...."},
	{"typedef int nullptr_t; nullptr_t nullptr = 2;", "EE.."},
	{"#include <stddef.h>\nint nullptr, unreachable;", "EE.."},
	{"int nullptr_t = 1, nullptr = 2;", "EEEE"},
	{"#include <stddef.h>\nnullptr_t n; int f(int a) { if (a) unreachable(); return __STDC_VERSION_STDDEF_H__ == 202311L; }", "..EE"},
	{"#include <stddef.h>\nint nullptr_t, unreachable;", "EEEE"},
	{"typedef __typeof__(nullptr) nullptr_t; nullptr_t n;", "..EE"},
	{"#if nullptr\n#error\n#endif\nint i;", "...."},
	{"int a = nullptr;", "EEEE"},
	{"double d = nullptr;", "EEEE"},
	{"nullptr_t n = 1;", "EEEE"},
	{"nullptr_t n = 0.0;", "EEEE"},
	{"nullptr_t n = (int *)0;", "EEEE"},
	{"long f(void) { return (long)nullptr; }", "EEEE"},
	{"double f(void) { return (double)nullptr; }", "EEEE"},
	{"nullptr_t f(int *p) { return (nullptr_t)p; }", "EEEE"},
	{"nullptr_t f(void) { return (nullptr_t)1; }", "EEEE"},
	{"int f(void) { return nullptr; }", "EEEE"},
	{"void f(int a) { f(nullptr); }", "EEEE"},
	{"void f(nullptr_t n) { n = (int *)0; }", "EEEE"},
	{"int f(void) { return nullptr < nullptr; }", "EEEE"},
	{"int f(int *p, nullptr_t n) { return p < n; }", "EEEE"},
	{"int f(int a) { return nullptr == a; }", "EEEE"},
	{"int f(nullptr_t n) { return n != 0.0; }", "EEEE"},
	{"void f(int c) { c ? nullptr : 0; }", "EEEE"},
	{"void f(int c) { c ? 1.0 : nullptr; }", "EEEE"},
	{"void f(void) { nullptr + 1; }", "EEEE"},
	{"void f(void) { 1 - nullptr; }", "EEEE"},
	{"void f(int *p) { p - nullptr; }", "EEEE"},
	{"void f(void) { nullptr & 1; }", "EEEE"},
	{"void f(int *p) { p[nullptr]; }", "EEEE"},
	{"void f(void) { -nullptr; }", "EEEE"},
	{"void f(void) { +nullptr; }", "EEEE"},
	{"void f(void) { ~nullptr; }", "EEEE"},
	{"void f(void) { *nullptr; }", "EEEE"},
	{"void f(void) { &*nullptr; }", "EEEE"},
	{"void f(void) { nullptr[0]; }", "EEEE"},
	{"void f(void) { &nullptr; }", "EEEE"},
	{"void f(nullptr_t n) { n->a; }", "EEEE"},
	{"void f(void) { nullptr(); }", "EE.."},
	{"void f(nullptr_t n) { n++; }", "EEEE"},
	{"void f(nullptr_t n) { --n; }", "EEEE"},
	{"void f(nullptr_t n) { n += 1; }", "EEEE"},
	{"void f(char c) { c += nullptr; }", "EEEE"},
	{"void f(int *p) { p += nullptr; }", "EEEE"},
	{"void f(void) { switch (nullptr) { default: ; } }", "EEEE"},
	{"void f(int x) { switch (x) { case nullptr: ; } }", "EEEE"},
	{"int a[nullptr];", "EEEE"},
	{"int a[2] = {[nullptr] = 1};", "EEEE"},
	{"enum { E = nullptr };", "EEEE"},
	{"struct { nullptr_t n : 3; } s;", "EEEE"},
	{"_Static_assert(nullptr);", "EEEE"},
}

func TestC23Forms(t *testing.T) { checkForms(t, c23Forms) }

// checkForms compiles each source with gaston, and with gcc if that is asked
// for, in the modes c23Modes, and compares what is refused with the table.
// '-' is not compared: gaston makes an error of what is a warning in gcc.
func checkForms(t *testing.T, forms []struct{ src, want string }) {
	t.Helper()
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for i, opts := range c23Modes {
		t.Run(opts, func(t *testing.T) {
			t.Parallel()
			dir := tree(t, nil)
			for _, tt := range forms {
				if tt.want[i] == '-' {
					continue
				}
				if err := os.WriteFile(filepath.Join(dir, "t.c"), []byte(tt.src+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				for _, cc := range compilers {
					r := runIn(t, dir, cc, append(strings.Fields(opts), "-w", "-c", "-o", os.DevNull, "t.c")...)
					if got := r.status != 0; got != (tt.want[i] == 'E') {
						t.Errorf("%s %s: refused: %v\n%s\n%s", filepath.Base(cc), opts, got, tt.src, r.stderr)
					}
				}
			}
		})
	}
}
