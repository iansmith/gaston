package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// transparentCase is a program and what gaston and gcc say of it: "" for
// nothing, a part of the warning, "error: " and a part of the error, or
// pointerError, gcc 14's error that is a warning in gcc 13.
type transparentCase struct{ src, says string }

const pointerError = "incompatible pointer type"

func checkTransparent(t *testing.T, tests []transparentCase, flags ...string) {
	t.Helper()
	bin := driverBin(t)
	for _, tt := range tests {
		dir := tree(t, map[string]string{"a.c": tt.src + "\n"})
		for _, cc := range []string{bin, "gcc"} {
			if cc == "gcc" && !checkGcc() {
				continue
			}
			r := runIn(t, dir, cc, append(flags, "-c", "-o", filepath.Join(dir, "a.o"), "a.c")...)
			says, isError := strings.CutPrefix(tt.says, "error: ")
			if tt.says == pointerError && cc != "gcc" {
				isError = true
			}
			// The two word their errors differently.
			if (r.status != 0) != isError || !isError && !strings.Contains(quotes.Replace(r.stderr), says) || says == "" && r.stderr != "" {
				t.Errorf("%s: %s\n\texit %d, %q, want %q", filepath.Base(cc), tt.src, r.status, r.stderr, tt.says)
			}
		}
	}
}

var quotes = strings.NewReplacer("‘", "'", "’", "'")

// TestTransparentUnionMode: which unions can be transparent, those whose
// machine mode is that of the first member.
func TestTransparentUnionMode(t *testing.T) {
	const refused = "union cannot be made transparent"
	var tests []transparentCase
	for _, tt := range []struct {
		members string
		ok      bool
	}{
		{"int *p; long *q;", true},
		{"int *p; long l;", true},
		{"int *p; struct { long a; } s;", true},
		{"long l; int i;", true},
		{"int i; long l;", false},
		{"int i; float f;", true},
		{"float f; int i;", false},
		{"float f;", false},
		{"double d;", false},
		{"long double d;", false},
		{"long l; double d;", true},
		{"_Bool b; char c;", true},
		{"enum { A } e; int i;", true},
		{"char a; int x[2];", false},
		{"int x[2]; char a;", true},
		{"int x[2]; long l;", true},
		{"int x[1]; float f;", true},
		{"float x[1]; int i;", false},
		{"float x[2]; long l;", true},
		{"int x[3]; char c;", true},
		{"char c[3];", true},
		{"char c[3]; char d[5];", true},
		{"char c[3]; int d;", true},
		{"int x[4]; __int128 i;", true},
		{"__int128 i; int x[4];", true},
		{"int x[5]; __int128 i;", true},
		{"long l; int x[5];", false},
		{"struct { double d; } s; double d;", false},
		{"struct { double d; } s; long l;", false},
		{"struct { long l; } s; double d;", true},
		{"struct { float x, y; } s; long l;", true},
		{"struct { float x, y; } s; double d;", true},
		{"struct { long a, b; } s; __int128 i;", true},
		{"struct { long a, b; } s; long double d;", true},
		{"struct { long a, b, c; } s; long l;", true},
		{"struct { int a[3]; } s; long l;", true},
		{"struct { char c[3]; } s; int i;", true},
		{"struct { char c[3]; } s; char d[2];", true},
		{"struct { char c[3]; int i; } s; long l;", true},
		{"struct { int i; struct { } e; } s; float f;", true},
		{"struct { float i; struct { } e; } s; int f;", false},
		{"struct { int i : 3; } s; int i;", true},
		{"_Complex float c; long l;", false},
		{"long l; _Complex float c;", true},
		{"_Complex double c;", false},
		{"union { int i; float f; } u; int i;", true},
		{"union { float f; } u; int i;", true},
		{"int j; int i : 3;", true},
		{"int i : 3; int j;", false},
		{"int : 3; int j;", false},
		{"", false},
		{"struct { } e; int i;", false},
		{"int i; struct { } e;", true},
		{"int i __attribute__((aligned(8)));", false},
		{"int i[2] __attribute__((aligned(16)));", false},
		{"long l; int i __attribute__((aligned(8)));", true},
	} {
		says := ""
		if !tt.ok {
			says = refused
		}
		tests = append(tests, transparentCase{fmt.Sprintf("union u { %s } __attribute__((transparent_union));", tt.members), says})
	}
	checkTransparent(t, tests)
}

// TestTransparentUnionPlace: what the attribute belongs to.
func TestTransparentUnionPlace(t *testing.T) {
	const ignored = "'transparent_union' attribute ignored"
	const isUnion, isNot = "", "error: incompatible"
	const u = "union { int *p; long *q; }"
	checkTransparent(t, []transparentCase{
		{"union U { int *p; long *q; } __attribute__((transparent_union)); void f(union U); void g(long *q) { f(q); }", isUnion},
		{"union __attribute__((transparent_union)) U { int *p; long *q; }; void f(union U); void g(long *q) { f(q); }", isUnion},
		{"union __attribute__((aligned(8), __transparent_union__)) U { int *p; long *q; }; void f(union U); void g(long *q) { f(q); }", isUnion},
		{"typedef " + u + " T __attribute__((transparent_union)); void f(T); void g(long *q) { f(q); }", isUnion},
		{"typedef " + u + " __attribute__((transparent_union)) T; void f(T); void g(long *q) { f(q); }", isUnion},
		{"__attribute__((transparent_union)) typedef " + u + " T; void f(T); void g(long *q) { f(q); }", isUnion},
		{"typedef __attribute__((transparent_union)) " + u + " T; void f(T); void g(long *q) { f(q); }", isUnion},
		{"void f(" + u + " __attribute__((transparent_union))); void g(long *q) { f(q); }", isUnion},
		{"void h(void) { typedef " + u + " T __attribute__((transparent_union)); void f(T); long l; f(&l); }", isUnion},
		{"typedef const " + u + " T __attribute__((transparent_union)); void f(T); void g(long *q) { f(q); }", isUnion},
		{"union U { int *p; long *q; }; void f(union U); void g(long *q) { f(q); }", isNot},
		{"typedef " + u + " T; void f(T); void g(long *q) { f(q); }", isNot},
		{"union __attribute__((transparent_union)) U; union U { int *p; long *q; }; void f(union U); void g(long *q) { f(q); }", isNot},

		{"union U { int *p; long *q; }; void f(union U x __attribute__((transparent_union)));", ignored},
		{"union U { int *p; long *q; }; union U x __attribute__((transparent_union));", ignored},
		{"struct S { int *p; } __attribute__((transparent_union));", ignored},
		{"typedef struct { int *p; } S __attribute__((transparent_union));", ignored},
		{"typedef " + u + " *P __attribute__((transparent_union));", ignored},
		{"typedef int T __attribute__((transparent_union));", ignored},
		{"int x __attribute__((transparent_union));", ignored},
		{"struct S { int x __attribute__((transparent_union)); };", ignored},
		{"enum E { A } __attribute__((transparent_union));", ignored},
		{"void f(void) __attribute__((transparent_union));", ignored},
		// In a type name.
		{"union U { int i; long q; }; int z = sizeof(union U __attribute__((transparent_union)));", ignored},
		{"union U { int *p; long *q; }; int z = sizeof(union U * __attribute__((transparent_union)));", ignored},
		{"union U { int *p; long *q; } __attribute__((transparent_union)); int z = sizeof(union U __attribute__((transparent_union)));", ""},
		{"int z = sizeof(union U { int *p; long *q; } __attribute__((transparent_union))); void f(union U); void g(long *q) { f(q); }", isUnion},
	})
	// In brackets. The places in which it says nothing whatever the type is
	// are in the matrix of TestStdAttributes.
	const call = " void f(union U); void g(long *q) { f(q); }"
	const callT = " void f(T); void g(long *q) { f(q); }"
	checkTransparent(t, []transparentCase{
		{"union [[gnu::transparent_union]] U { int *p; long *q; };" + call, isUnion},
		{"union [[gnu::__transparent_union__]] __attribute__((aligned(8))) U { int *p; long *q; };" + call, isUnion},
		{"union [[gnu::aligned(8)]] __attribute__((transparent_union)) U { int *p; long *q; };" + call, isUnion},
		{"union [[gnu::transparent_union]] U; union U { int *p; long *q; };" + call, isUnion},
		{"typedef union [[gnu::transparent_union]] { int *p; long *q; } T;" + callT, isUnion},
		{"typedef " + u + " [[gnu::transparent_union]] T;" + callT, isUnion},
		{"void h(void) { typedef " + u + " [[gnu::transparent_union]] T; void f(T); long l; f(&l); }", isUnion},
		{"union U { int *p; long *q; } [[gnu::transparent_union]];" + call, isNot},
		{"union U { int *p; long *q; } [[gnu::transparent_union]] v;" + call, isNot},
		{"[[gnu::transparent_union]] union U { int *p; long *q; };" + call, isNot},
		{"typedef " + u + " T [[gnu::transparent_union]];" + callT, isNot},
		{"[[gnu::transparent_union]] typedef " + u + " T;" + callT, isNot},

		{"typedef " + u + " T [[gnu::transparent_union]];", ignored},
		{"[[gnu::transparent_union]] typedef " + u + " T;", ignored},
		{"typedef struct { int *p; } [[gnu::transparent_union]] T;", ignored},
		{"struct [[gnu::transparent_union]] S { int *p; };", ignored},
		{"union U { int *p; long *q; }; union U x [[gnu::transparent_union]];", ignored},
		{"union U { int *p; long *q; }; union [[gnu::transparent_union]] U;", "type attributes ignored after type is already defined"},
		{"union [[gnu::transparent_union]] U { int i; long l; };", "union cannot be made transparent"},
		{"typedef union { int i; long l; } [[gnu::transparent_union]] T;", ignored},
	})
}

// TestTransparentUnionUnsupported: gcc makes the type of the typedef name
// transparent and leaves the union; to gaston they are one type.
func TestTransparentUnionUnsupported(t *testing.T) {
	for _, src := range []string{
		"typedef union U { int *p; long *q; } T __attribute__((transparent_union));",
		"typedef union { int *p; long *q; } T, T2 __attribute__((transparent_union));",
		"typedef union { int *p; long *q; } T __attribute__((transparent_union)), T2;",
		"typedef union { int *p; long *q; } T; typedef T T2 __attribute__((transparent_union));",
		"typedef union U { int *p; long *q; } [[gnu::transparent_union]] T;",
		"typedef union { int *p; long *q; } T; typedef T [[gnu::transparent_union]] T2;",
		"union U { int *p; long *q; }; void f(union U [[gnu::transparent_union]] x);",
		"union U { int *p; long *q; }; void f(__typeof__(union U __attribute__((transparent_union))) x);",
	} {
		if _, l := parseAttrs(src); l.errors != 1 || !strings.Contains(l.firstError, "is not supported") {
			t.Errorf("%s: %d errors (%s)", src, l.errors, l.firstError)
		}
	}
}

// TestTransparentUnionArgument: which arguments convert, and that nothing
// but an argument does.
func TestTransparentUnionArgument(t *testing.T) {
	const refused = "error: incompatible"
	const discards = "discards 'const' qualifier"
	const num = "union __attribute__((transparent_union)) U { long l; int i; char c; }; void f(union U); "
	const ptr = "struct s; union __attribute__((transparent_union)) U { int *i; char *c; const long *l; struct s *s; void (*fn)(int); }; void f(union U); "
	const void_ = "union __attribute__((transparent_union)) U { int *i; void *v; }; void f(union U); "
	var tests []transparentCase
	for _, tt := range []struct{ decls, params, arg, says string }{
		{num, "long x", "x", ""},
		{num, "int x", "x", ""},
		{num, "char x", "x", ""},
		{num, "union U x", "x", ""},
		{num, "const union U x", "x", ""},
		{num, "const int x", "x", ""},
		{num, "", "'a'", ""},
		{num, "", "0", ""},
		{num, "short x", "x", refused},
		{num, "unsigned x", "x", refused},
		{num, "unsigned long x", "x", refused},
		{num, "long long x", "x", refused},
		{num, "double x", "x", refused},
		{num, "int *x", "x", refused},
		{num, "union V { long l; } x", "x", refused},
		{ptr, "int *x", "x", ""},
		{ptr, "char *x", "x", ""},
		{ptr, "int x[3]", "x", ""},
		{ptr, "struct s *x", "x", ""},
		{ptr, "long *x", "x", ""},
		{ptr, "const long *x", "x", ""},
		{ptr, "void *x", "x", ""},
		{ptr, "void (*x)(int)", "x", ""},
		{ptr, "", "0", ""},
		{ptr, "", "(void *)0", ""},
		{ptr, "", "\"str\"", ""},
		{ptr, "const int *x", "x", discards},
		{ptr, "const char *x", "x", discards},
		{ptr, "short *x", "x", refused},
		{ptr, "unsigned *x", "x", refused},
		{ptr, "signed char *x", "x", refused},
		{ptr, "void (*x)(long)", "x", refused},
		{ptr, "int x", "x", refused},
		{ptr, "long x", "x", refused},
		{ptr, "double x", "x", refused},
		{void_, "short *x", "x", ""},
		{void_, "const short *x", "x", discards},
		{void_, "const int *x", "x", discards},
	} {
		tests = append(tests, transparentCase{fmt.Sprintf("%svoid g(%s) { f(%s); }", tt.decls, tt.params, tt.arg), tt.says})
	}
	tests = append(tests,
		transparentCase{num + "union U g(int i) { return i; }", refused},
		transparentCase{num + "void g(int i) { union U u = i; }", refused},
		transparentCase{num + "void g(int i) { union U u; u = i; }", refused},
		transparentCase{num + "void h(union U *); void g(int *p) { h(p); }", pointerError},
	)
	checkTransparent(t, tests)
	checkTransparent(t, []transparentCase{
		{num + "void g(int i) { f(i); }", "ISO C prohibits argument conversion to union type"},
		{num + "void g(union U u) { f(u); }", ""},
	}, "-pedantic")
}

// TestTransparentUnionDeclarations: a declaration with the type of a member
// in place of the union agrees with one with the union.
func TestTransparentUnionDeclarations(t *testing.T) {
	const u = "union __attribute__((transparent_union)) U { int *i; long *l; short s; }; "
	const conflict = "error: conflicting types"
	checkTransparent(t, []transparentCase{
		{u + "void f(union U); void f(int *);", ""},
		{u + "void f(union U); void f(long *);", ""},
		{u + "void f(long *); void f(union U);", ""},
		{u + "void f(union U); void f(long *p) { }", ""},
		{u + "void f(int, union U, ...); void f(int, long *, ...);", ""},
		{u + "void f(union U); void g(void) { void f(long *); }", ""},
		{u + "void f(union U); void (*p)(long *) = f;", ""},
		{u + "void f(long *); void (*p)(union U) = f;", ""},
		{u + "void f(union U); void f(char *);", conflict},
		{u + "void f(union U); void f(short);", conflict},
		{u + "void f(union U); void f(int *, int);", conflict},
		{u + "void f(union U); int f(int *);", conflict},
		{"union V { int *i; long *l; }; void f(union V); void f(int *);", conflict},
		{u + "void f(union U); void (*p)(char *) = f;", pointerError},
		// The composite type has the member's type.
		{u + "void f(union U); void f(int *); void g(long *l) { f(l); }", pointerError},
		{u + "void f(int *); void f(union U); void g(long *l) { f(l); }", pointerError},
	})
}
