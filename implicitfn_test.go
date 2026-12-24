package main

import (
	"os"
	"os/exec"
	"sort"
	"strings"
	"testing"
)

// TestImplicitFunctions: a call of a function that has not been declared
// declares it as "int f()" for the rest of the block. gcc 13 warns from C99 on
// and rejects it with -pedantic-errors there; the verdicts are those of
// oldCModes, and GASTON_CHECK_GCC=1 compares them with gcc.
func TestImplicitFunctions(t *testing.T) {
	// Without gaston's own runtime, whose functions are known without a header.
	noStdInc = true
	defer func() { noStdInc = false }()
	checkOldC(t, []oldCCase{
		// a call declares the function, once in a file
		{`int main(){ return foo(1); }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int main(){ return foo(1) + foo(2); }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(){ double d = foo(1); return d; }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(){ return foo(); }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(){ return foo(bar(1)); }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(){ return foo(1.5, "a", 'c'); }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`struct s { int a; }; int f(struct s v){ return foo(v); }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(){ return __foo(1); }`, "ww.E.", "implicit declaration of function '__foo'"},
		{`int foo(int); static int foo(int x){ return x; }`, "EEEEE", "static declaration of 'foo' follows non-static declaration"},
		{`int f(){ return __foo__(1); }`, "ww.E.", "implicit declaration of function '__foo__'"},
		{`int f(){ return main(); }`, "ww.E.", "implicit declaration of function 'main'"},
		{`int f(x) { return x ? f(x - 1) : 0; }`, "ww.E.", "type of 'x' defaults to 'int'"},
		// only a call of the name, and only if it names nothing else
		{`int main(){ return foo(1); } typedef int foo;`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(){ foo(1); return 0; } int g(){ int (*p)() = foo; return 0; }`, "EEEEE", "undefined variable 'foo'"},
		{`int f(){ int (*p)(); foo(1); p = foo; return 0; }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(){ int (*p)() = foo; return 0; }`, "EEEEE", "undefined variable 'foo'"},
		{`int f(){ return foo; }`, "EEEEE", "undefined variable 'foo'"},
		{`int f(){ return (foo)(1); }`, "EEEEE", "'foo' undeclared"},
		{`int f(){ return (*foo)(1); }`, "EEEEE", "undefined variable 'foo'"},
		{`int f(int foo){ return foo(1); }`, "EEEEE", "called object 'foo' is not a function or function pointer"},
		{`int f(){ int foo; return foo(1); }`, "EEEEE", "called object 'foo' is not a function or function pointer"},
		{`int x = foo(1);`, "EEEEE", "global 'x': initializer must be a constant"},
		{`int f(){ return foo(1); } int (*foo)(int);`, "EEEEE", "'foo' redeclared as a different kind of symbol"},
		{`int f(){ return ((foo))(1); }`, "EEEEE", "'foo' undeclared"},
		{`int foo; int f(){ return foo(1); }`, "EEEEE", "called object 'foo' is not a function or function pointer"},
		{`typedef int foo; int f(){ return foo(1); }`, "EEEEE", "syntax error"},
		{`int f(){ typedef int foo; return foo(1); }`, "EEEEE", "syntax error"},
		// its scope is the block: another block declares it again, without a second warning
		{`int f(){ { foo(1); } return foo(2); }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(){ int foo(); return foo(1); } int g(){ return foo(2); }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(){ extern int foo(int); return foo(1); } int g(){ return foo(2); }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(){ int foo(int); return foo(1); } static int foo(int x){ return x; }`, "EEEEE", "static declaration of 'foo' follows non-static declaration"},
		{`int f(){ int foo(int, int); return foo(1, 2); } int foo(int x){ return x; }`, "EEEEE", "conflicting types for 'foo'"},
		{`int f(){ int foo(int, int); return foo(1, 2); } int g(){ return foo(1); }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(){ int foo(int, int); return foo(1, 2); } int g(){ return foo(1); } int foo(int x){ return x; }`, "EEEEE", "conflicting types for 'foo'"},
		{`int f(){ int foo(int); return foo(1); } int g(){ int foo(int); return foo(2); }`, ".....", ""},
		{`int f(){ int foo(int); return foo(1); } int g(){ int foo(long); return foo(2); }`, "EEEEE", "conflicting types for 'foo'"},
		{`int f(){ int foo(int); return foo(1); } int foo(int x){ return x; } int g(){ return foo(2); }`, ".....", ""},
		{`static int foo(int x){ return x; } int f(){ int foo(int); return foo(1); } int g(){ return foo(2); }`, ".....", ""},
		{`int foo(int); int f(){ int foo(int); return foo(1); } int g(){ return foo(2); }`, ".....", ""},
		{`int f(){ { int foo(int); foo(1); } return foo(2); }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(){ { int foo(int); foo(1); } { int (*p)(int) = foo; } return 0; }`, "EEEEE", "undefined variable 'foo'"},
		{`int f(){ int foo(int); { foo(1); } return foo(2); }`, ".....", ""},
		{`int f(){ foo(1); { int foo(); foo(2); } return foo(3); }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(){ foo(1); { int foo(char); foo(2); } return foo(3); }`, "EEEEE", "conflicting types for 'foo': it was called without a declaration, as 'int foo()'"},
		{`int f(){ char foo(); return foo(1); } int g(){ return foo(2); }`, "EEEEE", "incompatible implicit declaration of function 'foo'"},
		{`int f(){ for (;;) { foo(1); } } int g(){ if (foo(2)) return foo(3); return 0; }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(){ int x = ({ foo(1); }); int (*p)() = foo; return x; }`, "EEEEE", "undefined variable 'foo'"},
		// a declaration of the program that follows
		{`int main(){ return foo(1); } int foo(int x){ return x; }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int main(){ return foo(1); } int foo(x){ return x; }`, "ww.E.", "type of 'x' defaults to 'int'"},
		{`int main(){ return foo(1); } int foo(char x){ return x; }`, "EEEEE", "conflicting types for 'foo': it was called without a declaration, as 'int foo()'"},
		{`int main(){ return foo(1); } int foo(int x, ...){ return x; }`, "EEEEE", "conflicting types for 'foo': it was called without a declaration, as 'int foo()'"},
		{`int main(){ return foo(1); } double foo(int x){ return x; }`, "EEEEE", "conflicting types for 'foo': it was called without a declaration, as 'int foo()'"},
		{`int main(){ return foo(1); } void foo(int x){ }`, "wwwEE", "implicit declaration of function 'foo'"},
		{`int main(){ return foo(1); } long foo(int x){ return x; }`, "EEEEE", "conflicting types for 'foo': it was called without a declaration, as 'int foo()'"},
		{`int main(){ return foo(1); } unsigned foo(int x){ return x; }`, "EEEEE", "conflicting types for 'foo': it was called without a declaration, as 'int foo()'"},
		{`int main(){ return foo(1); } char *foo(int x){ return 0; }`, "EEEEE", "conflicting types for 'foo': it was called without a declaration, as 'int foo()'"},
		{`int main(){ return foo(1); } static int foo(int x){ return x; }`, "EEEEE", "static declaration of 'foo' follows non-static declaration"},
		{`int main(){ return foo(1); } int foo(int);`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int main(){ return foo(1); } int foo();`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int main(){ return foo(1); } extern int foo(void);`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int main(){ return foo(1); } int foo(void) { return 0; }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int main(){ return foo(1); } int foo;`, "EEEEE", "'foo' redeclared as a different kind of symbol"},
		{`int f(){ return foo(1); } int g(){ return foo(2); }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(){ return foo(1); } int g(){ return foo(2, 3); }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(){ return foo(1); } int g(){ extern double foo(int); return foo(2); }`, "EEEEE", "conflicting types for 'foo': it was called without a declaration, as 'int foo()'"},
		{`int f(){ return foo(1); } void g(){ int foo; foo = 2; }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(){ return foo(1); } int foo(int x){ return x; } int foo(int x);`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(){ return foo(1); } int foo(); int foo(char c) { return c; }`, "EEEEE", "conflicting types for 'foo'"},
		{`int f(){ return foo(1); } extern int foo(); double foo();`, "EEEEE", "conflicting types for 'foo'"},
		{`int f(){ return foo(1); } void foo(char c) { }`, "wwwEE", "implicit declaration of function 'foo'"},
		{`int f(){ return foo(1); } void foo();`, "wwwEE", "implicit declaration of function 'foo'"},
		{`int f(){ return foo(1); } void *foo();`, "EEEEE", "conflicting types for 'foo': it was called without a declaration, as 'int foo()'"},
		{`int f(){ return foo(1); } struct s { int a; } foo();`, "EEEEE", "conflicting types for 'foo': it was called without a declaration, as 'int foo()'"},
		{`int f(){ return foo(1); } inline int foo(int x) { return x; }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(){ return foo(1); } enum { foo };`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(){ return foo(1); } int foo(int) __attribute__((noreturn));`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(){ return f2(1) + f3(2); } int f2(a) { return a; } static f3(a) { return a; }`, "EEEEE", "static declaration of 'f3' follows non-static declaration"},
		// in a constant expression, which the parser evaluates
		{`int f(){ return sizeof foo(1); }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int a[sizeof foo(1)];`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int a[sizeof foo(1)]; int (*p)() = foo;`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int a[sizeof foo(1)]; double foo();`, "EEEEE", "conflicting types for 'foo': it was called without a declaration, as 'int foo()'"},
		{`int f(){ int a[sizeof foo(1)]; return sizeof a; }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(){ static int a[sizeof foo(1)]; return sizeof a; }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`struct s { int a[sizeof foo(1)]; };`, "ww.E.", "implicit declaration of function 'foo'"},
		{`enum { A = sizeof foo(1) };`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(int x){ switch (x) { case sizeof foo(1): return 1; } return 0; }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int f(){ __typeof__(foo(1)) x = 1; return x; }`, "ww.E.", "implicit declaration of function 'foo'"},
		{`struct s { int b : sizeof foo(1); };`, "ww.E.", "implicit declaration of function 'foo'"},
		{`int x = sizeof foo(1);`, "ww.E.", "implicit declaration of function 'foo'"},
		// the library functions that gcc declares itself
		{`int f(){ return cabs(1); }`, "wwwEw", "implicit declaration of function 'cabs'"},
		{`double f(){ return creal(csqrt(-4)) + cimagf(conjf(2)); }`, "wwwEw", "implicit declaration of function 'creal'"},
		{`void f(){ exit(1); } void g(){ exit(2, 3); }`, "EEEEE", "'exit' expects 1 args, got 2"},
		{`void f(){ exit(1); } void (*p)(int) = exit;`, "EEEEE", "undefined variable 'exit'"},
		{`int f(){ return _Exit(1), 0; }`, ".....", ""},
		{`int main(){ return strlen("x"); }`, "wwwEw", "implicit declaration of function 'strlen'"},
		{`int main(){ printf("x"); exit(0); }`, "wwwEw", "implicit declaration of function 'printf'"},
		{`int main(){ return abs(-1) + puts("x") + strcmp("a", "b"); }`, "ww.E.", "implicit declaration of function 'abs'"},
		{`int main(){ double d = sqrt(2); return d; }`, "wwwEw", "implicit declaration of function 'sqrt'"},
		{`int main(){ char *p = malloc(4); return p == 0; }`, "wwwEw", "implicit declaration of function 'malloc'"},
		{`int main(){ return strlen("x"); } unsigned long strlen(const char *s) { return 1; }`, "wwwEw", "implicit declaration of function 'strlen'"},
		{`int main(){ return strlen("x"); } int strlen(char *s) { return 1; }`, "wwwEw", "implicit declaration of function 'strlen'"},
		{`int main(){ return strlen("x"); } static unsigned long strlen(const char *s) { return 1; }`, "wwwEw", "implicit declaration of function 'strlen'"},
		{`int main(){ exit(0); } void exit(int c) { for (;;); }`, "wwwEw", "implicit declaration of function 'exit'"},
		{`int main(){ exit(0); } int exit(int c) { return c; }`, "wwwEw", "implicit declaration of function 'exit'"},
		{`int main(){ return strlen("x", 2); }`, "EEEEE", "'strlen' expects 1 args, got 2"},
		{`int main(){ return strlen(); }`, "EEEEE", "'strlen' expects 1 args, got 0"},
		{`int f(){ return strlen("x"); } int g(){ return strlen("y"); }`, "wwwEw", "implicit declaration of function 'strlen'"},
		{`int f(){ return strlen("x"); } int g(){ void *p = strlen; return 0; }`, "EEEEE", "undefined variable 'strlen'"},
		{`int f(){ return _Exit(1); }`, "EEEEE", "in function 'f': return value: void cannot be converted to a scalar"},
		{`int f(){ return towlower(1); }`, "wwwEw", "implicit declaration of function 'towlower'"},
		{`int f(int strlen){ return strlen; }`, ".....", ""},
		{`int f(){ return sqrt(4); } double sqrt(double x) { return x; }`, "wwwEw", "implicit declaration of function 'sqrt'"},
		{`int f(){ return sqrt(4); } float sqrt(float x) { return x; }`, "wwwEw", "implicit declaration of function 'sqrt'"},
		{`int f(){ return sqrt(4); } int sqrt;`, "wwwEw", "implicit declaration of function 'sqrt'"},
	})
}

// TestImplicitBuiltinTypes: the library functions that get a type of their own
// when a call declares them are those of gcc, with gcc's types.
func TestImplicitBuiltinTypes(t *testing.T) {
	var typed, untyped []string
	for name := range gccBuiltins() {
		typed = append(typed, name)
	}
	for name := range untypedBuiltins() {
		untyped = append(untyped, name)
		if gccBuiltins()[name] != nil {
			t.Errorf("%s has a type and has none", name)
		}
	}
	sort.Strings(typed)
	sort.Strings(untyped)
	// Measured with gcc 13.3: 717 functions, of which 5 for each of 75 functions
	// of <math.h> and <complex.h> are for the _FloatN types; and _Exit, which
	// gcc declares visibly.
	if len(typed) != 717-5*75+1 || len(untyped) != 5*75 {
		t.Errorf("%d functions with a type and %d without", len(typed), len(untyped))
	}
	for _, tt := range []struct{ expr, typ string }{
		{`strlen("x")`, "unsigned long"}, {"malloc(1)", "void *"}, {`strchr("x", 'x')`, "char *"},
		{"sqrt(4)", "double"}, {"sqrtf(4)", "float"}, {"sqrtl(4)", "long double"},
		{"llabs(1)", "long long"}, {"lround(1)", "long"}, {`printf("x")`, "int"}, {"abs(1)", "int"},
		{"modf(1, 0)", "double"}, {"ilogbf(1)", "int"}, {"towlower(1)", "unsigned"},
		{"cabsf(1)", "float"}, {"csqrt(1)", "_Complex double"}, {"conjl(1)", "_Complex long double"},
	} {
		src := "int f(void) { return _Generic(" + tt.expr + ", " + tt.typ + ": 1); }"
		if _, err := quietly(t, func() error { return compileSource(t, src) }); err != nil {
			t.Errorf("%s is not %s: %v", tt.expr, tt.typ, err)
		}
	}
	if os.Getenv("GASTON_CHECK_GCC") == "" {
		return
	}
	gcc := func(src string, opts ...string) string {
		cmd := exec.Command("gcc", append(opts, "-fsyntax-only", "-x", "c", "-")...)
		cmd.Stdin = strings.NewReader(src)
		out, _ := cmd.CombinedOutput()
		return string(out)
	}
	// The types: each declaration is compatible with gcc's own.
	var decls strings.Builder
	for _, name := range typed {
		decls.WriteString("extern __typeof__(__builtin_" + name + ") " + name + ";\n")
	}
	if out := gcc(decls.String()+gccBuiltinSource(), "-Werror"); out != "" {
		t.Errorf("gcc has other types:\n%s", out)
	}
	// The names: gcc gives each a type that is not "int f()", and no others of
	// the functions that it is known to declare itself.
	var calls strings.Builder
	others := strings.Fields("abs puts putchar strcmp strncmp memcmp isalpha toupper fputs atoi getenv")
	for _, name := range append(append(typed, untyped...), others...) {
		calls.WriteString("void call_" + name + "(void) { " + name + "(); }\n")
	}
	out := gcc(calls.String())
	incompatible := func(name string) bool {
		return strings.Contains(out, "incompatible implicit declaration of built-in function \u2018"+name+"\u2019")
	}
	for _, name := range append(typed, untyped...) {
		if incompatible(name) == isReserved(name) {
			t.Errorf("%s: gcc reports an incompatible implicit declaration: %v", name, incompatible(name))
		}
	}
	for _, name := range others {
		if incompatible(name) {
			t.Errorf("%s: gcc gives it a type of its own", name)
		}
	}
}

// compileSource compiles the program src to an object file that it discards.
func compileSource(t *testing.T, src string) error {
	t.Helper()
	dir, err := os.MkdirTemp(testTmp, "src-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(dir+"/t.c", []byte(src+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return compileObjPath(dir+"/t.c", dir+"/t.o", nil)
}
