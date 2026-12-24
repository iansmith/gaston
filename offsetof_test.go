package main

import "testing"

// offsetofForms are uses of __builtin_offsetof, right and wrong.
var offsetofForms = []struct{ src, want string }{
	{"#include <stddef.h>\n#include <stdio.h>\nstruct in { int b, c[4]; };\nstruct s { char a; struct in in[3]; union { long v; char w[3]; }; int m[2][3]; };\nstatic unsigned long at(int i) { return __builtin_offsetof(struct s, in[i].c[i + 1]); }\nstatic int calls;\nstatic int next(void) { return ++calls; }\nint fixed[__builtin_offsetof(struct s, in[1].c[2])];\nint main(void) {\n    printf(\"%zu %zu %zu\\n\", at(0), at(2), sizeof fixed);\n    printf(\"%zu %zu %zu\\n\", offsetof(struct s, w[2]), offsetof(struct s, m[1]), offsetof(struct s, in->c));\n    printf(\"%zu %zu\\n\", __builtin_offsetof(struct { char a, b; long c; }, c), offsetof(struct s, m[next()][next()]));\n    printf(\"%d %d\\n\", calls, _Generic(offsetof(struct s, v), unsigned long: 1, default: 0));\n    int *p = offsetof(struct s, a);\n    printf(\"%d\\n\", p == NULL);\n    return 0;\n}", "...."},
	{"struct s { int a; struct { int b, c[4]; } in[3]; }; int x[__builtin_offsetof(struct s, in[1].c[2])];", "...."},
	{"struct s { int a; struct { int b, c[4]; } in[3]; }; unsigned long f(int i) { return __builtin_offsetof(struct s, in[i].c[i + 1]); }", "...."},
	{"struct s { int a; int b[4]; }; int x = __builtin_offsetof(struct s, b[4]);", "...."},
	{"struct s { int a; int b[4]; }; int x = __builtin_offsetof(struct s, b[5]);", "...."},
	{"struct s { int a; int b[4]; }; int x = __builtin_offsetof(struct s, b[-1]);", "...."},
	{"struct s { int a; int b[]; }; int x = __builtin_offsetof(struct s, b[7]);", "...."},
	{"struct s { int a; int b[4]; }; int x = __builtin_offsetof(struct s, c);", "EEEE"},
	{"struct s { int a : 3; }; int x = __builtin_offsetof(struct s, a);", "EEEE"},
	{"struct s; int x = __builtin_offsetof(struct s, a);", "EEEE"},
	{"int x = __builtin_offsetof(int, a);", "EEEE"},
	{"struct s { int a; int *p; }; int x = __builtin_offsetof(struct s, p[1]);", "EEEE"},
	{"struct t { int z; }; struct s { int a; struct t *p; }; int x = __builtin_offsetof(struct s, p->z);", "EEEE"},
	{"struct s { int a; struct { int u; union { int v; char w[3]; }; }; }; int x[__builtin_offsetof(struct s, w[1])];", "...."},
	{"int x = __builtin_offsetof(struct { int a, b; }, b);", "...."},
	{"int x = __builtin_offsetof(union { int a; char b; }, b);", "...."},
	{"struct s { int a, b; }; int x = __builtin_offsetof(struct s, (b));", "EEEE"},
	{"struct s { int a, b; }; int x = __builtin_offsetof(struct s, 0);", "EEEE"},
	{"struct s { int a, b; }; int x = __builtin_offsetof(struct s, b.c);", "EEEE"},
	{"struct s { int a, b; }; int x = __builtin_offsetof(struct s, b[0]);", "EEEE"},
	{"struct s { int a, b; }; _Static_assert(_Generic(__builtin_offsetof(struct s, b), unsigned long: 1), \"\");", "...."},
	{"struct s { int a, b; }; int x = __builtin_offsetof(const struct s, b);", "...."},
	{"struct s { int a, b; }; struct s v; int x = __builtin_offsetof(typeof(v), b);", "...E"},
	{"typedef struct s { int a, T; } T; int x = __builtin_offsetof(T, T);", "...."},
	{"typedef int T; struct s { int a; struct { int T; } in; }; int x = __builtin_offsetof(struct s, in.T);", "...."},
	{"struct s { int a, b[2]; }; int x = __builtin_offsetof(struct s, b[1.0]);", "EEEE"},
	{"struct s { int a, b[2]; }; int x = __builtin_offsetof(struct s, b[(char)1]);", "...."},
	{"struct s { int a, b[2][3]; }; int x[__builtin_offsetof(struct s, b[1][2])]; int y = __builtin_offsetof(struct s, b[1]);", "...."},
	{"struct s { int a, b[2][3]; }; int x = __builtin_offsetof(struct s, b[0][3]); int y = __builtin_offsetof(struct s, b[0][4]);", "...."},
	{"struct s { int a, b; }; int x = __builtin_offsetof(struct s, b) + 1; int *p = __builtin_offsetof(struct s, a);", "...."},
	{"struct s { int a, b; }; int f(void) { __builtin_offsetof(struct s, b); return __builtin_offsetof(struct s, b)[(int *)8]; }", "...."},
	{"struct s { int a, b; }; int x = __builtin_offsetof(struct s);", "EEEE"},
	{"int x = __builtin_offsetof(void, a);", "EEEE"},
	{"struct s { int a, b; }; int x = __builtin_offsetof(struct s *, b);", "EEEE"},
	{"struct s { int a, b; }; int x = __builtin_offsetof(struct s[2], b);", "EEEE"},
	{"struct s { int a, b[2]; }; int x = __builtin_offsetof(struct s, b[]);", "EEEE"},
	{"#define offsetof(t, m) __builtin_offsetof(t, m)", "...."},
	{"int __builtin_offsetof;", "EEEE"},
	{"struct s { _Alignas(16) char a; char b; } __attribute__((packed)); int x[__builtin_offsetof(struct s, b)];", "...."},
	{"struct s { int a, b[2]; }; int f(int i) { static int x = __builtin_offsetof(struct s, b[i]); return x; }", "EEEE"},
	{"struct s { int a, b[2]; }; int i; int x[__builtin_offsetof(struct s, b[i])];", "EEEE"},
	{"void f(int n) { struct s { int a; int (*p)[n]; }; int x = __builtin_offsetof(struct s, p); }", "...."},
	{"enum { A = __builtin_offsetof(struct { char c; long l; }, l) }; int f(int x) { switch (x) { case __builtin_offsetof(struct { char c; int l; }, l): return A; } return 0; }", "...."},
}

// TestOffsetof compiles offsetofForms, whose results are those of gcc 13.
// testdata/c23/offsetof.c has the values.
func TestOffsetof(t *testing.T) { checkForms(t, offsetofForms) }
