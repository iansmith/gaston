package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runOutput runs a program and returns what it printed.
func runOutput(t *testing.T, bin string) string {
	t.Helper()
	out, err := progCmd(bin).Output()
	if err != nil {
		t.Fatalf("run %s: %v, stdout:\n%s", filepath.Base(bin), err, out)
	}
	return string(out)
}

// TestTLSGccLink compiles the programs of testdata/tls with gaston, links them
// with the host's linker and C library, and compares their output with that of
// the same sources compiled by gcc. Files of the two compilers also mix.
func TestTLSGccLink(t *testing.T) {
	requireInterop(t)
	dir := t.TempDir()
	compile := func(cc, name string) string {
		src, obj := "testdata/tls/"+name+".c", filepath.Join(dir, name+"-"+cc+".o")
		if cc == "gaston" {
			if err := compileObjPath(src, obj, nil); err != nil {
				t.Fatal(err)
			}
		} else if out, err := exec.Command("gcc", "-w", "-O2", "-fno-pie", "-c", "-o", obj, src).CombinedOutput(); err != nil {
			t.Fatalf("gcc: %v\n%s", err, out)
		}
		return obj
	}
	run := func(objs ...string) string {
		bin := strings.TrimSuffix(objs[0], ".o") + ".bin"
		args := append([]string{"-static", "-pthread", "-Wl,--fatal-warnings", "-o", bin}, objs...)
		if out, err := exec.Command("gcc", args...).CombinedOutput(); err != nil {
			t.Fatalf("gcc link: %v\n%s", err, out)
		}
		return runOutput(t, bin)
	}
	for _, files := range [][]string{{"objects"}, {"align"}, {"single"}, {"extern_main", "extern_defs"}, {"weak_main", "weak_defs"}} {
		var ref []string
		for _, f := range files {
			ref = append(ref, compile("gcc", f))
		}
		want := run(ref...)
		mixes := [][]string{{"gaston"}}
		if len(files) == 2 {
			mixes = [][]string{{"gaston", "gaston"}, {"gaston", "gcc"}, {"gcc", "gaston"}}
		}
		for _, ccs := range mixes {
			var objs []string
			for i, f := range files {
				objs = append(objs, compile(ccs[i], f))
			}
			if got := run(objs...); got != want {
				t.Errorf("%v by %v: got\n%swant\n%s", files, ccs, got, want)
			}
		}
	}
}

// TestTLSSpecifier: where __thread and _Thread_local may stand.
func TestTLSSpecifier(t *testing.T) {
	for _, tt := range []struct{ src, err string }{
		{"__thread int a;", ""},
		{"_Thread_local int a = 1;", ""},
		{"static __thread int a;", ""},
		{"_Thread_local static int a;", ""},
		{"int _Thread_local a;", ""},
		{"static _Alignas(64) __thread int a;", ""},
		{"__thread int (*f)(void), *(*g[2])(int);", ""},
		{"extern __thread int a; __thread int a = 2;", ""},
		{"struct s { int m; }; __thread struct s a, *b;", ""},
		{"struct s { int m; }; struct s __thread a;", ""},
		{"void f(void) { static __thread int a; extern __thread int b; a = b; }", ""},
		{"int a; void f(void) { static __thread int a; a = 1; }", ""},
		{"__thread int v; __thread long *a = 0; long g; __thread long *p = &g;", ""},

		{"void f(void) { __thread int a; }", "'__thread' on automatic variable 'a'"},
		{"void f(void) { if (1) { _Thread_local int a = 1; } }", "'_Thread_local' on automatic variable 'a'"},
		{"void f(__thread int a) {}", "'__thread' on a parameter"},
		{"void f(int a, _Thread_local int b);", "'_Thread_local' on a parameter"},
		{"__thread int f(void);", "'__thread' on function 'f'"},
		{"static __thread int f(void) { return 1; }", "'__thread' on function 'f'"},
		{"void f(void) { extern __thread int g(void); }", "'__thread' on function 'g'"},
		{"struct s { __thread int a; };", "'__thread' on a struct or union member"},
		{"struct s { int b; struct { _Thread_local int a; } c; };", "'_Thread_local' on a struct or union member"},
		{"typedef __thread int T;", "'__thread' on something other than a variable"},
		{"void f(void) { typedef __thread int T; }", "'__thread' on something other than a variable"},
		{"int a __thread;", "'__thread' after the declared name"},
		{"int a, __thread b;", "'__thread' after the declared name"},
		{"extern int a; __thread int a;", "'a' is declared both thread-local and not"},
		{"__thread int a; void f(void) { extern int a; a = 1; }", "'a' is declared both thread-local and not"},
		{"__thread int a; int *p = &a;", "the address of thread-local 'a' is not a constant"},
		{"__thread int a[4]; __thread int *p = &a[1];", "the address of thread-local 'a' is not a constant"},
		{"__thread int a[4]; int *p = a;", "the address of thread-local 'a' is not a constant"},
		{"void f(void) { static __thread int a; static int *p = &a; *p = 1; }", "is not a constant"},
		{`__thread int a __attribute__((section("own")));`, `thread-local 'a' cannot be placed in section "own"`},
	} {
		got := compileError(t, tt.src)
		if (tt.err == "") != (got == "") || !strings.Contains(got, tt.err) {
			t.Errorf("%s\n\tgot %q, want %q", tt.src, got, tt.err)
		}
	}
}

// compileError returns the first error of compiling src, "" if there is none.
func compileError(t *testing.T, src string) string {
	t.Helper()
	lex := newLexer(src, "test.c")
	yyParse(lex)
	if lex.errors > 0 {
		return lex.firstError
	}
	if err := semCheck(lex.result, false); err != nil {
		return err.Error()
	}
	if _, err := genObjectBytes(genIR(lex.result)); err != nil {
		return err.Error()
	}
	return ""
}
