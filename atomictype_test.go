package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// compileErrorAll is compileError for errors that are found only when the IR
// is generated.
func compileErrorAll(t *testing.T, src string) (msg string) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			err, ok := r.(layoutError)
			if !ok {
				panic(r)
			}
			msg = err.Error()
		}
	}()
	return compileError(t, src)
}

// TestAtomicTypeErrors: the constraints on _Atomic that gcc enforces, and the
// accesses gaston cannot make atomic. With GASTON_CHECK_GCC set, gcc must
// refuse each program too, except where gccAccepts says what it does instead.
func TestAtomicTypeErrors(t *testing.T) {
	const decls = "typedef int arr[4]; typedef int fn(void);\n" +
		"struct three { char c[3]; }; struct big { long a, b; }; struct pair { int a, b; };\n"
	for _, tt := range []struct {
		name, src, want string
		gccAccepts      string
	}{
		{"array", "_Atomic arr a;", "'_Atomic'-qualified array type", ""},
		{"function", "_Atomic fn f;", "'_Atomic'-qualified function type", ""},
		{"specifier of array", "_Atomic(arr) a;", "'_Atomic'-qualified array type", ""},
		{"specifier of function", "_Atomic(fn) f;", "'_Atomic'-qualified function type", ""},
		{"specifier of atomic", "_Atomic(_Atomic int) a;", "'_Atomic' applied to a qualified type", ""},
		{"specifier of const", "_Atomic(const int) a;", "'_Atomic' applied to a qualified type", ""},
		{"specifier twice", "_Atomic(_Atomic(int)) a;", "'_Atomic' applied to a qualified type", ""},
		{"bit-field", "struct b { _Atomic int bf : 3; };", "bit-field 'bf' has atomic type", ""},

		{"read of 3 bytes", "_Atomic struct three s; struct three f(void) { return s; }",
			"access to an _Atomic object of 3 bytes needs the locks of libatomic", "calls libatomic"},
		{"write of 16 bytes", "_Atomic struct big b; void f(struct big *p) { b = *p; }",
			"access to an _Atomic object of 16 bytes needs the locks of libatomic", "calls libatomic"},
		{"update of __int128", "_Atomic __int128 w; void f(void) { w++; }",
			"access to an _Atomic object of 16 bytes needs the locks of libatomic", "calls libatomic"},
		{"long double", "_Atomic long double x; long double f(void) { return x; }",
			"access to an _Atomic object of 16 bytes needs the locks of libatomic", "calls libatomic"},
		{"x ?: y of __int128", "_Atomic __int128 w; int f(void) { return w ?: 1; }",
			"access to an _Atomic object of 16 bytes needs the locks of libatomic", "calls libatomic"},
		{"__auto_type of __int128", "_Atomic __int128 w; int f(void) { __auto_type x = w; return x != 0; }",
			"access to an _Atomic object of 16 bytes needs the locks of libatomic", "calls libatomic"},
		{"through a pointer", "int f(_Atomic struct three *p, struct three *q) { *p = *q; return 0; }",
			"access to an _Atomic object of 3 bytes needs the locks of libatomic", "calls libatomic"},
		{"double _Complex", "_Atomic double _Complex z; double f(void) { z += 1; return 0; }",
			"access to an _Atomic _Complex double of 16 bytes needs the locks of libatomic, which is not provided; 1, 2, 4 and 8 bytes are done inline, as _Complex float is", "calls libatomic"},
		{"long double _Complex", "_Atomic(long double _Complex) z; int f(void) { return z == 0; }",
			"access to an _Atomic _Complex long double of 32 bytes needs the locks of libatomic", "calls libatomic"},

		{"member", "_Atomic struct pair s; int f(void) { return s.a; }",
			"accessing a member 'a' of an atomic structure", "warns, and reads the member alone"},
		{"member through a pointer", "int f(_Atomic struct pair *p) { return p->b; }",
			"accessing a member 'b' of an atomic structure", "warns, and reads the member alone"},
		{"pointer to plain", "_Atomic int a; int *p = &a;",
			"warning: initialization of incompatible pointer types: one target is _Atomic", "warns"},
		{"pointer to atomic", "int i; void f(void) { _Atomic int *q; q = &i; }",
			"warning: assignment of incompatible pointer types: one target is _Atomic", "warns"},
		{"redeclared", "extern int x; _Atomic int x;", "x", ""},

		// gcc keeps _Atomic in a function type, where other qualifiers go.
		{"return type", "_Atomic int f(void); int f(void);", "conflicting types for 'f'", ""},
		{"return type of a typedef", "typedef _Atomic int ai; int f(void); ai f(void) { return 1; }", "conflicting types for 'f'", ""},
		{"parameter", "int g(_Atomic int a); int g(int a);", "conflicting types for 'g'", ""},
		{"pointer to function", "_Atomic int f(void); int (*p)(void) = f;", "warning: initialization of incompatible pointer types", "warns"},
		{"pointer to function with parameter", "int g(_Atomic int a); int (*p)(int) = g;", "warning: initialization of incompatible pointer types", "warns"},
		{"narrow parameter without prototype", "int g(); int g(_Atomic short a) { return a; }", "conflicting types for 'g'", ""},
		{"old-style, then prototype", "int g(a) _Atomic short a; { return a; } int g(int);", "prototype for 'g' declares argument 1 with incompatible type", ""},
		{"old-style float, then prototype", "int g(a) _Atomic float a; { return a; } int g(double);", "prototype for 'g' declares argument 1 with incompatible type", ""},
		{"prototype, then old-style", "int g(int); int g(a) _Atomic int a; { return a; }", "argument 'a' doesn't match prototype", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			src := decls + tt.src + "\n"
			compile := compileErrorAll
			if strings.HasPrefix(tt.want, "warning: ") {
				compile = complaint
			}
			if got := compile(t, src); !strings.Contains(got, tt.want) {
				t.Errorf("got error %q, want %q", got, tt.want)
			}
			if os.Getenv("GASTON_CHECK_GCC") != "" {
				dir := t.TempDir()
				file := filepath.Join(dir, "p.c")
				if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
				out, err := exec.Command("gcc", "-c", "-o", filepath.Join(dir, "p.o"), file).CombinedOutput()
				if (err == nil) != (tt.gccAccepts != "") {
					t.Errorf("gcc: %v, want it to accept: %q\n%s", err, tt.gccAccepts, out)
				}
			}
		})
	}
}

// TestAtomicTypeAccepted: _Atomic is a keyword without any header, in every
// place a qualifier can stand and as a specifier; what is never accessed can
// have any size. gcc accepts each too.
func TestAtomicTypeAccepted(t *testing.T) {
	for name, src := range map[string]string{
		"qualifier":     "_Atomic int a; int _Atomic b; const _Atomic int c = 1; _Atomic volatile long d; int f(void) { return a + b + c + d; }",
		"specifier":     "_Atomic(int) a; _Atomic (unsigned char) b; const _Atomic(long) c = 2; static _Atomic(int *) p; int f(void) { return a + b + c + (p == 0); }",
		"pointers":      "int *_Atomic p; _Atomic int *q; _Atomic(int) *r; _Atomic(_Atomic(int) *) s; int f(void) { return *p + *q + *r + *s; }",
		"declarators":   "_Atomic int a[3], *b, c(void); void f(_Atomic int n, _Atomic(char) *s, int *_Atomic t);",
		"typedef":       "typedef _Atomic int ai; typedef _Atomic(long) al; ai a; al b; const ai c = 3; long f(void) { return a + b + c; }",
		"cast":          "int f(long v) { return (_Atomic int)v + (_Atomic(char))v + sizeof(_Atomic(short)); }",
		"never read":    "struct big { long a, b; }; _Atomic struct big b; _Atomic __int128 w; unsigned long f(void) { return sizeof b + _Alignof(w) + (unsigned long)&b; }",
		"void pointer":  "_Atomic int a; void *p = &a; void f(_Atomic int *q) { void *v = q; q = v; }",
		"same type":     "extern _Atomic int x; _Atomic int x; _Atomic int *p = &x; void f(void) { _Atomic int *q = p; q = &x; }",
		"complex":       "_Atomic float _Complex a; _Atomic double _Complex b; _Atomic(long double _Complex) c; float f(void) { a *= 2; a = a + 1; return __real__ a + __imag__ b + __real__ c + sizeof c + _Alignof(b); }",
		"function type": "_Atomic(int) f(void); _Atomic int f(void); const _Atomic int f(void) { return 2; } _Atomic int (*q)(void) = f; int g(const _Atomic int a); int g(_Atomic int a); int (*p)(_Atomic int) = g; int h(); int h(_Atomic int a) { return a; }",
		"old style":     "int g(_Atomic int); int g(a) _Atomic short a; { return a; } double h(_Atomic double); double h(x) _Atomic float x; { return x; } int k(a) _Atomic int a; { return a; } int m(void) { return k(1); }",
		"struct member": "struct s { _Atomic int n; _Atomic(struct s *) next; } v; int f(void) { v.n++; return v.next == 0; }",
	} {
		t.Run(name, func(t *testing.T) {
			if got := compileErrorAll(t, src+"\n"); got != "" {
				t.Errorf("got error %q", got)
			}
			if os.Getenv("GASTON_CHECK_GCC") != "" {
				dir := t.TempDir()
				file := filepath.Join(dir, "p.c")
				if err := os.WriteFile(file, []byte(src+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				if out, err := exec.Command("gcc", "-c", "-o", filepath.Join(dir, "p.o"), file).CombinedOutput(); err != nil || len(out) > 0 {
					t.Errorf("gcc: %v\n%s", err, out)
				}
			}
		})
	}
}

// TestAtomicTypePlan9: the Plan 9 backend has no atomic operations and says
// so for an object of atomic type.
func TestAtomicTypePlan9(t *testing.T) {
	lex := newLexer("_Atomic int i; int main(void) { return i++; }\n", "test.c")
	yyParse(lex)
	if lex.errors > 0 {
		t.Fatal(lex.firstError)
	}
	if err := semCheck(lex.result, false); err != nil {
		t.Fatal(err)
	}
	err := checkPlan9(genIR(lex.result))
	if err == nil || !strings.Contains(err.Error(), "-asm: main: the atomic builtins are not supported") {
		t.Errorf("got error %v", err)
	}
}
