package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// constraints_test.go: constraint violations that gaston used to accept. Each
// test is a table for checkSeverities, which GASTON_CHECK_GCC=1 compares with
// gcc; the declarations of compatDecls are in scope.

// TestArraySizeIsInteger: C11 6.7.6.2p1.
func TestArraySizeIsInteger(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "int x[i]; int y[(char)i]; int z[i][i + 1]; typedef int T[i]; T w; l = sizeof(int[i]) + sizeof x;", false},
		{always, "int x[1.5];", false},
		{always, "int x[d];", false},
		{always, "int x[ip];", false},
		{always, "int x[2][d];", false},
		{always, "typedef int T[d];", false},
		{always, "l = sizeof(int[d]);", false},
		{always, "int x[1.5];", true},
	})
}

// TestSizeofBitField: C11 6.5.3.4p1.
func TestSizeofBitField(t *testing.T) {
	const bits = "struct { int a : 3, b; } x, *p = &x; "
	checkSeverities(t, []sevTest{
		{ok, bits + "l = sizeof x.b + sizeof(p->a + 1) + sizeof(0, p->a) + sizeof(+x.a) + sizeof(x.a = 1) + __alignof__(x.b);", false},
		{always, bits + "l = sizeof x.a;", false},
		{always, bits + "l = sizeof(p->a);", false},
		{always, bits + "l = __alignof__(x.a);", false},
	})
}

// TestMemberOperators: C11 6.5.2.3p1-2.
func TestMemberOperators(t *testing.T) {
	const decls = "struct s x, y[2], g(void), *h(void); "
	checkSeverities(t, []sevTest{
		{ok, decls + "i = x.a + sp->a + y->a + y[1].a + g().a + h()->a + (*h()).a + (&x)->a + (*sp).a;", false},
		{always, decls + "i = sp.a;", false},
		{always, decls + "i = x->a;", false},
		{always, decls + "i = y.a;", false},
		{always, decls + "i = g()->a;", false},
		{always, decls + "i = h().a;", false},
		{always, decls + "i = i.a;", false},
		{always, decls + "i = i->a;", false},
		{always, decls + "i = ipp->a;", false},
	})
}

// TestCastTypes: a cast names a scalar type or void (C11 6.5.4p2).
func TestCastTypes(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "(void)i; i = (int)l; ip = (int *)a3; fp = (F *)f0; ap3 = (A3 *)ip; i = ((F *)f0)(1); (void)(I)d;", false},
		{always, "(int[3])ip;", false},
		{always, "(A3)a3;", false},
		{always, "(int[])ip;", false},
		{always, "(int(void))f0;", false},
		{always, "(F)f1;", false},
	})
}

// TestStorageClasses: C11 6.7.1p2, 6.7.5p3, 6.8.5p3, 6.9p2, 6.9.1p4.
func TestStorageClasses(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "register int x = 1; auto int y = 2; static int z; extern int w; typedef int T; extern int g(void); int h(void);", false},
		{ok, "for (register int k = 0; k < 2; k++) { static int n; n++; } for (auto int k = 0, m = 1; k < m; k++) ;", false},
		{ok, "_Alignas(8) auto int x; _Alignas(8) static int y;", false},
		{ok, "int g(register int x); extern int y = 1; static int h(void); extern int h(void); static inline int k(void) { return 0; }", true},
		{always, "static extern int x;", true},
		{always, "typedef static int x;", true},
		{always, "static static int x;", true},
		{always, "typedef register int T;", false},
		{always, "register static int x;", false},
		{always, "register int x;", true},
		{always, "auto int x;", true},
		{always, "register int g(void);", true},
		{always, "register int g(void) { return 0; }", true},
		{ifPedantic, "auto int g(void) { return 0; }", true},
		{always, "static int g(void);", false},
		{always, "register int g(void);", false},
		{always, "auto int g(void);", false},
		{always, "extern int x = 1;", false},
		{always, "_Alignas(8) register int x;", false},
		{always, "for (static int k = 0;;) ;", false},
		{always, "for (extern int k;;) ;", false},
		{always, "for (int g(void);;) ;", false},
		{always, "for (typedef int T;;) ;", false},
		{always, "int g(auto int x);", true},
		{always, "int g(static int x);", true},
		{always, "struct r { register int a; };", true},
		{always, "struct r { auto int a; };", true},
		{always, "i = sizeof(register int);", false},
		{ifPedantic, "inline int x;", true},
		{ifPedantic, "inline int x;", false},
		{ifPedantic, "typedef inline int T;", true},
	})
}

// TestRegisterAddress: a register variable has no address (C11 6.5.3.2p1).
func TestRegisterAddress(t *testing.T) {
	const decls = "register int x = 1, y[3], *q = &i; register struct { int a, b[2]; } r, *rp = 0; "
	checkSeverities(t, []sevTest{
		{ok, decls + "ip = &*q; ip = &q[1]; ip = &rp->a; ip = &rp->b[1]; r.a = x; i = sizeof y + sizeof r; { int x; ip = &x; }", false},
		{ok, "int g(register int *p) { return &*p == &p[1]; }", true},
		{always, decls + "ip = &x;", false},
		{always, decls + "ipp = &q;", false},
		{always, decls + "ip = &y[1];", false},
		{always, decls + "ip = &r.a;", false},
		{always, decls + "ip = &r.b[1];", false},
		{always, decls + "{ register int z; { int x; } ip = &z; }", false},
		{always, "int g(register int p) { return &p != 0; }", true},
	})
}

// TestTagKinds: a tag names one kind of type in its scope, and an enum is
// defined once (C11 6.7.2.3p1-3).
func TestTagKinds(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "enum k { K }; enum k x; enum k *g(enum k); struct r { struct r *next; union w { int a; } w; } y; union w z;", true},
		{ok, "void g(void) { union s { int b; } x; enum t { T }; { struct e { int a; } y; } struct u; struct u *p; }", true},
		{ok, "struct r; struct r; struct r { int a; }; struct r; typedef struct r R; R x; struct r y;", true},
		{always, "union s x;", true},
		{always, "enum s { S };", true},
		{always, "struct e { int a; };", true},
		{always, "struct e *p;", true},
		{always, "union r; struct r { int a; };", true},
		{always, "struct r; union r *p;", true},
		{always, "struct r *p; union r { int a; };", true},
		{always, "typedef struct r R; typedef union r U;", true},
		{always, "void g(struct r *p); struct r { int a; }; enum r x;", true},
		{always, "struct r { struct q *q; }; struct q { int a; }; union q *p;", true},
		{always, "struct r { enum k { K } k; }; struct k z;", true},
		{always, "union s x;", false},
		{always, "struct e { int b; } x; enum e y;", false},
		{always, "i = sizeof(struct r { int a; }) + sizeof(union r { int b; });", false},
		{always, "enum k { K }; enum k { L };", true},
		{always, "i = sizeof(enum k { K }) + sizeof(enum k { L });", false},
	})
}

// TestPrototypeScope: a tag or an enumeration constant declared in a parameter
// list ends with it (C11 6.2.1p4), but in a function definition it is declared
// in the block of the body.
func TestPrototypeScope(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "void g(struct r *); union r { int a; };", true},
		{ok, "void g(struct r *); void h(struct r *); void k(union r *); enum r { R };", true},
		{ok, "void g(struct r *); struct r { int a; }; struct r v; void h(struct r *p) { p->a = 1; }", true},
		{ok, "struct r; void g(struct r *p); void g(struct r *p); struct r { int a; }; void h(struct r *q) { g(q); }", true},
		{ok, "struct r { void (*cb)(struct q *); union q *p; }; struct t2 { void (*cb)(struct q2 *); }; enum q2 { Q };", true},
		{ok, "void g(void (*cb)(struct r *), union r *q) { union r *p = q; }", true},
		{ok, "void g(void (*cb)(struct r *)) { union r { int a; } v; }", true},
		{ok, "void (*g(struct q *x))(struct r *) { struct q *y = x; union r *z; return 0; }", true},
		{ok, "void g(struct r *p) { struct r *q = p; }", true},
		{ok, "void g(struct r *p) { struct r { int a; }; p->a = 1; }", true},
		{ok, "void g(struct r { int a; } *p) { p->a = 1; struct r v; v.a = 2; }", true},
		{ok, "void g(struct r { struct r *next; } *p) { p = p->next; }", true},
		{ok, "void g(enum k { K, L } x); int K;", true},
		{ok, "void g(enum k { K, L } x) { enum k y = L; x = y; } int K; enum k { L };", true},
		{ok, "void g(enum { K = 3 } x, int a[K]) { int b[K]; }", true},
		{ok, "void g(struct { enum { K, L } k; } *p) { p->k = L; } int K;", true},
		{ok, "int x = sizeof(void (*)(struct r *)); void (*gp)(struct r *) = 0; union r { int a; };", true},
		{ok, "void g(struct r *); union r { int a; } v; struct q { int a; } w; void h(struct q *); h(&w);", false},
		{ok, "typedef int T; void g(int T) { T = 1; } void h(int T); T y;", true},
		{ok, "{ void g(int (*I)(void)); I x = 1; i = x; }", false},
		{always, "void g(struct r *, union r *);", true},
		{always, "void g(struct r *p) { union r *q; }", true},
		{always, "void g(struct r *p) { p->a = 1; }", true},
		{always, "void g(struct r *p) { { struct r { int a; }; p->a = 1; } }", true},
		{always, "void (*g(struct q *x))(struct r *) { union q *y; return 0; }", true},
		{always, "void g(struct r { int a; } *p); struct r v;", true},
		{always, "void g(struct r { int a; } *p); struct r *q; int h(void) { return q->a; }", true},
		{always, "void g(struct r *p); void g(struct r *p);", true},
		{always, "void g(enum k { K, L } x); int h(void) { return K; }", true},
		{always, "void g(enum k { K, L } x) { enum k y = L; x = y; } int h(void) { return L; }", true},
		{always, "int x = sizeof(struct r *); union r { int a; };", true},
		{always, "void g(union r { int a; } *p), h(union r *q) { q->a = 1; }", true},
		{unlessLoose, "void g(struct r *p); struct r { int a; }; void h(struct r *q) { g(q); }", true},
		{unlessLoose, "void g(void (*cb)(struct r *), struct r *q) { cb(q); }", true},
		{unlessLoose, "void g(struct r *); struct r { int a; } v; g(&v);", false},
		{always, "void g(enum k { K, L } x) { enum k y = L; x = y; } enum k z;", true},
	})
}

// TestUnevaluatedOperands: the operand of sizeof, _Alignof and typeof, the
// controlling expression of _Generic and the associations it does not select
// are not evaluated, but they are expressions with all their constraints.
func TestUnevaluatedOperands(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "i = sizeof(*sp) + sizeof sp->a + sizeof(i + 1) + sizeof(*sp = *sp) + _Alignof(struct s) + __alignof__(*sp);", false},
		{ok, "i = _Generic(*sp, struct s: 1, default: 2) + _Generic(i, int: *sp, default: *sp).a + _Generic(ip, int *: *ip, default: i);", false},
		{ok, "__typeof__(*sp) x = *sp; __typeof__(i ? *sp : *sp) y = x; __typeof__(sp->a + 1) z = y.a; i = z;", false},
		{always, "i = sizeof(*sp + 1);", false},
		{always, "i = sizeof(-*sp);", false},
		{always, "i = sizeof(!*sp);", false},
		{always, "i = sizeof((int)*sp);", false},
		{always, "i = sizeof(*sp ? 1 : 2);", false},
		{always, "i = sizeof(*sp && 1);", false},
		{always, "i = sizeof(i = *sp);", false},
		{always, "i = sizeof(f1(*sp));", false},
		{always, "i = sizeof(ip[*sp]);", false},
		{always, "i = sizeof(f0() + (void)0);", false},
		{always, "i = sizeof(sizeof(*sp + 1));", false},
		{always, "i = sizeof(struct s){ *sp + 1 };", false},
		{always, "i = sizeof(({ if (*sp) i++; i; }));", false},
		{always, "int n = 2; int v[n]; i = sizeof(v[*sp]);", false},
		{always, "int x[sizeof(*sp + 1)];", true},
		{always, "i = _Alignof(*sp + 1);", false},
		{always, "i = __alignof__(*sp + 1);", false},
		{always, "__typeof__(*sp + 1) x;", false},
		{always, "__typeof__(*sp + 1) x;", true},
		{always, "__typeof__((int)*sp) x;", true},
		{always, "i = _Generic(*sp + 1, int: 1, default: 2);", false},
		{always, "i = _Generic(i, int: 1, default: *sp + 1);", false},
		{always, "i = _Generic(i, long: *sp + 1, default: 2);", false},
		{always, "i = _Generic(i, long: ip + d, default: 2);", false},
		{always, "i = _Generic(i, long: undeclared, default: 2);", false},
		{always, "i = _Generic(i, long: f1(1, 2), default: 2);", false},
		{always, "i = _Generic(i, long: ip - lp, default: 2);", false},
		{always, "i = _Generic(i, int *: *i, default: i);", false},
		{always, "i = __builtin_constant_p(*sp + 1);", false},
		{always, "i = __builtin_classify_type(*sp + 1);", false},
	})
}

// TestSizeofFunction: sizeof and _Alignof do not take a function or void
// (C11 6.5.3.4p1). GNU C does: the size is 1 and a function is aligned as
// code is. A function designator is not the pointer it converts to elsewhere.
func TestSizeofFunction(t *testing.T) {
	sa := func(cond string) string { return "_Static_assert(" + cond + ", \"\");" }
	checkSeverities(t, []sevTest{
		{ok, sa("sizeof(&f1) == 8 && sizeof(fp) == 8 && sizeof(0, f1) == 8 && sizeof(1 ? f1 : f1) == 8 && sizeof(int (*)(int)) == 8"), false},
		{ok, sa("__alignof__(f1) == 4 && __alignof__(&f1) == 8 && __alignof__(fp) == 8"), false},
		{ok, "F *g = f1; __typeof__(f1) h1; __typeof__(*f1) h2; __typeof__(*fp) h3; __typeof__(&f1) h4 = f1; i = h1(1) + h2(2) + h3(3) + h4(4) + g(5);", false},
		{ok, "__typeof__(*fp) h; int h(int n) { return n; }", true},
		{ifPedantic, sa("sizeof(f1) == 1"), false},
		{ifPedantic, sa("sizeof f1 == 1"), false},
		{ifPedantic, sa("sizeof(*f1) == 1"), false},
		{ifPedantic, sa("sizeof(**f1) == 1"), false},
		{ifPedantic, sa("sizeof(*fp) == 1"), false},
		{ifPedantic, sa("sizeof(**fp) == 1"), false},
		{ifPedantic, "F *g = f1; " + sa("sizeof(*g) == 1"), false},
		{ifPedantic, "struct { int (*m)(int); } v; " + sa("sizeof(*v.m) == 1 && sizeof(v.m) == 8"), false},
		{ifPedantic, "int (*a[3])(int); " + sa("sizeof(*a[0]) == 1 && sizeof(a[0]) == 8 && sizeof(*a) == 8"), false},
		{ifPedantic, sa("sizeof(F) == 1"), false},
		{ifPedantic, sa("sizeof(int (int)) == 1"), true},
		{ifPedantic, sa("__alignof__(*fp) == 4"), false},
		{ifPedantic, sa("__alignof__(F) == 4"), false},
		{ifPedantic, sa("sizeof(void) == 1"), true},
		{ifPedantic, sa("__alignof__(void) == 1"), false},
		{ifPedantic, sa("sizeof(*vp) == 1"), false},
		{ifPedantic, sa("sizeof(f0(), (void)0) == 1"), false},
		{always, sa("sizeof(f1) == 8"), false},
		{always, sa("sizeof(*fp) == 8"), false},
		{always, sa("sizeof(F) == 8"), false},
		{always, sa("__alignof__(f1) == 8"), false},
	})
}

// TestForDeclarations: the first clause of a for statement declares objects
// and nothing else (C11 6.8.5p3): no tag and no enumeration constant.
func TestForDeclarations(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "for (struct s v = { 0 }, *p = &v; p->a < 1; v.a++) ;", false},
		{ok, "for (struct { int a; } v = { 0 }; v.a < 1; v.a++) ;", false},
		{ok, "for (enum e v = E0; v < E1; v++) ;", false},
		{ok, "for (int k = 0; k < sizeof(enum { K, L }) + sizeof(struct r { int a; }); k += L + sizeof(union w { int a; })) ;", false},
		{ok, "for (int k = 0, (*g)(struct r *) = 0; k < 1 && !g; k++) ;", false},
		{ok, "for (int k = __extension__({ struct r { int a; } v = { 1 }; enum { K = 1 }; v.a + K; }); k < 1; k++) ;", false},
		{ok, "for (;;) { struct r { int a; } v; enum { K }; v.a = K; break; }", false},
		{ok, "for (i = sizeof(enum { K, L }) + sizeof(struct r { int a; }); i < L; i += sizeof(struct r)) ;", false},
		{ok, "for (sizeof(enum { K = 1 }); ; ) { i = K; break; }", false},
		{always, "for (struct r { int a; } v = { 0 }; v.a < 1; v.a++) ;", false},
		{always, "for (struct r *p = 0; p; ) ;", false},
		{always, "for (struct r; ; ) ;", false},
		{always, "for (union w { int a; } v = { 0 }; v.a < 1; v.a++) ;", false},
		{always, "for (enum k { K, L } v = K; v < L; v++) ;", false},
		{always, "for (enum { K, L } v = K; v < L; v++) ;", false},
		{always, "for (int k = sizeof(struct r { int a; }); k < 1; k++) ;", false},
		{always, "for (int k = sizeof(enum { K, L }); k < 1; k++) ;", false},
		{always, "for (int k = 0, a[sizeof(struct r { int a; })]; k < 1; k++) ;", false},
		{always, "for (__typeof__(struct r { int a; } *) p = 0; p; ) ;", false},
		{always, "if (i) for (struct r *p = 0; p; ) ;", false},
	})
}

// TestParameterBounds: the bound of an array parameter is an integer
// expression (C11 6.7.6.2p1), though the parameter is a pointer.
func TestParameterBounds(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "void g(int n, int a[n], int b[n][n + 1], int c[static 3], int d[const 2 * n], char e[sizeof(a)]);", true},
		{ok, "void g(int n, int a[n], int b[n][n]) { a[0] = b[0][0]; } void h(int a[E1 + 2], int b[sizeof(int)]) { a[0] = b[0]; }", true},
		{ok, "void g(int k, int a[k = 4], int (*b)[k += 1]); int n = 2; int v[n = 3], w[n *= 2][i = n]; v[0] = w[0][0];", false},
		{always, "void g(int a[E1 = 4]) { }", true},
		{always, "int v[3, 4];", false},
		{always, "void g(int a[-1]);", true},
		{always, "void g(int a[-1]) { }", true},
		{always, "void g(int a[E0 - 1][2]);", true},
		{always, "void g(int a[1.5]);", true},
		{always, "void g(int a[1.5]) { }", true},
		{always, "void g(int a[d]);", true},
		{always, "void g(int a[ip]) { }", true},
		{always, "void g(int a[\"x\"]);", true},
		{always, "void g(struct s v, int a[v]);", true},
		{always, "void g(int a[3][1.5]);", true},
		{always, "void g(int n, int a[n][sp]);", true},
		{always, "void g(int a[undeclared]) { }", true},
		{always, "void g(int n, int a[n + undeclared]) { }", true},
		{always, "i = sizeof(int (*)(int a[1.5]));", false},
	})
}

// TestRedeclarations: an identifier is declared once in a scope and name
// space, unless its declarations name one object, function or type
// (C11 6.7p3). The block of a function body is the scope of its parameters.
func TestRedeclarations(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "int k; int k; extern int k; int k = 1; void g(void); void g(void) {} typedef int T; typedef int T;", true},
		{ok, "struct r { int k; }; enum { k }; struct k { int k; }; void g(int k) { k = 1; } void h(void) { enum { k = 2 }; int a[k]; }", true},
		{ok, "void g(int k) { { enum { k }; } int h(int k); void (*p)(int k, int j); typedef int k2; extern int j; }", true},
		{ok, "int g(int g); int g(int g) { return g; } int h(int a, int a2), h2(int a); typedef void cb(int x, int x2); void q(struct { enum { K } m; } *p, int j) { j = K; }", true},
		{ok, "if (i) { enum { k }; } else { enum { k }; } for (int k = 0; k < 1; k++) { enum { k = 3 }; }", false},
		{ok, "enum { k }; struct r { int k; } v = { .k = k }; int g(int k); goto k; k: ;", false},
		{ok, "int g(void); int g(void); extern int k; extern int k; typedef int T; typedef int T;", false},
		{always, "int k; enum { k };", false},
		{always, "enum { k }; int k;", false},
		{always, "enum { k }; enum { k };", false},
		{always, "enum { k, k };", false},
		{always, "enum { k }; typedef int k;", false},
		{always, "enum { k }; void k(void);", false},
		{always, "enum { k }; extern int k;", false},
		{always, "enum { k }; enum { k };", true},
		{always, "enum { k }; int k;", true},
		{always, "int k; enum { k };", true},
		{always, "void k(void); enum { k };", true},
		{always, "enum { k }; void k(void) { }", true},
		{always, "void g(int k) { enum { k = 50 }; }", true},
		{always, "void g(int k) { typedef int k; }", true},
		{always, "void g(int k) { extern int k; }", true},
		{always, "void g(int k) { int k(void); }", true},
		{always, "void g(int k) { int k; }", true},
		{always, "void g(int k, int k);", true},
		{always, "void g(int k, int k) { }", true},
		{always, "void g(int k, int (*h)(int j, int j));", true},
		{always, "void g(enum { K } a) { int K; }", true},
		{always, "void g(int a[(int)sizeof(enum { K })], int K);", true},
	})
}

// TestDefinitionAttributes: in a function definition GNU C takes attributes
// before the declarator, not between it and the body.
func TestDefinitionAttributes(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "__attribute__((unused)) int g(int a) { return a; } int __attribute__((unused)) h(int a) { return a; }", true},
		{ok, "int g(int a) __attribute__((unused)); int g(int a) { return a; } int h(__attribute__((unused)) int a, int b __attribute__((unused))) { return a; }", true},
		{ok, "int g(int a) __attribute__((unused)), h(int b) __attribute__((unused)); int (*gp)(void) __attribute__((unused)) = 0; int v[2] __attribute__((unused)) = { 1, 2 };", true},
		{ok, "struct r { int a; } __attribute__((packed)) v = { 1 }; int g(int a) { struct { int a; } __attribute__((packed)) w = { 1 }; return w.a + a; }", true},
		{always, "int g(int a) __attribute__((unused)) { return a; }", true},
		{always, "int g(int a) __attribute__((aligned(16))) { return a; }", true},
		{always, "int g(int a) __attribute__((noinline)) __attribute__((unused)) { return a; }", true},
		{always, "int g(int a) __attribute__((aligned(16), unused)) { return a; }", true},
		{always, "int g(int a) __attribute__(()) { return a; }", true},
		{always, "int g(int a) __attribute__((weak)) { return a; }", true},
		{always, "int (*g(int a))(int) __attribute__((unused)) { return 0; }", true},
	})
}

// TestPointerArithmetic: arithmetic needs a pointer to a complete object type
// (C11 6.5.6p2). GNU C counts in bytes for void and for functions; gcc reports
// it with -Wpointer-arith, which -pedantic turns on.
func TestPointerArithmetic(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "ip = ip + 1; ip++; --ip; ip -= 2; l = ip - ip; vpp++; vpp = vpp + 1; l = vpp - vpp; i = ip[1] + 1[ip]; cp = (char *)vp + 1;", false},
		{ok, "int (**gpp)(int) = &fp; gpp++; gpp += 1; l = gpp - gpp; fp = gpp[0];", false},
		{ifPedantic, "vp = vp + 1;", false},
		{ifPedantic, "vp = 1 + vp;", false},
		{ifPedantic, "vp = vp - 1;", false},
		{ifPedantic, "vp += 1;", false},
		{ifPedantic, "vp -= 1;", false},
		{ifPedantic, "vp++;", false},
		{ifPedantic, "--vp;", false},
		{ifPedantic, "l = vp - vp;", false},
		{ifPedantic, "l = (cvp + 2) - cvp;", false},
		{ifPedantic, "i = &vp[1] == vp;", false},
		{ifPedantic, "fp = fp + 1;", false},
		{ifPedantic, "fp += 1;", false},
		{ifPedantic, "fp++;", false},
		{ifPedantic, "l = fp - fp;", false},
		{ifPedantic, "l = (f1 + 1) - f1;", false},
		{always, "undef++;", false},
		{always, "undef = undef + 1;", false},
		{always, "l = undef - undef;", false},
		{always, "i = fp[1] == fp;", false},
	})
}

// TestGenericAssociations: the types of a generic selection are complete
// object types, no two of them compatible, and one of them or "default"
// matches (C11 6.5.1.1p2).
func TestGenericAssociations(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "i = _Generic(i, int: 1, const int: 2, long: 3, long long: 4, unsigned: 5, char: 6, signed char: 7, unsigned char: 8);", false},
		{ok, "i = _Generic(ip, int *: 1, const int *: 2, int *const: 3, void *: 4, int (*)[3]: 5, int (*)(int): 6, default: 7);", false},
		{ok, "i = _Generic(sp, struct s *: 1, struct t *: 2, union u *: 3) + _Generic(e, enum e: 1, enum e2: 2, int: 3);", false},
		{ok, "i = _Generic(a3, int *: 1) + _Generic(f1, int (*)(int): 1) + _Generic(ci, int: 1) + _Generic(\"a\", char *: 1);", false},
		{always, "i = _Generic(i, int: 1, int: 2);", false},
		{always, "i = _Generic(i, int: 1, I: 2);", false},
		{always, "i = _Generic(i, long: 1, int: 2, long: 3);", false},
		{always, "i = _Generic(e, unsigned: 1, enum e: 2);", false},
		{always, "i = _Generic(ip, int *: 1, I *: 2);", false},
		{always, "i = _Generic(ap3, int (*)[3]: 1, int (*)[]: 2);", false},
		{always, "i = _Generic(fp, int (*)(int): 1, F *: 2);", false},
		{always, "i = _Generic(i, default: 1, default: 2);", false},
		{always, "i = _Generic(i, int: 1, void: 2);", false},
		{always, "i = _Generic(i, int: 1, struct undefined: 2);", false},
		{always, "i = _Generic(i, int: 1, int[]: 2);", false},
		{always, "i = _Generic(i, int: 1, int(void): 2);", false},
		{always, "i = _Generic(i, int: 1, F: 2);", false},
		{always, "i = _Generic(i, int: 1, int[i]: 2);", false},
		{always, "i = _Generic(i, long: 1, char: 2);", false},
		{always, "i = _Generic(ci, const int: 1);", false},
		{always, "i = _Generic(a3, int[3]: 1);", false},
		{always, "i = _Generic(lp, int *: 1, long long *: 2);", false},
		{always, "i = _Generic(sp, struct t *: 1, union u *: 2);", false},
	})
}

// TestIntegerSuffixes: C11 6.4.4.1p1.
func TestIntegerSuffixes(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "ll = 1ull + 1llu + 1LLU + 1uLL + 1Ull + 1LLu + 1lu + 1UL + 1Lu + 1uL + 1u + 1U + 1l + 1L + 1ll + 1LL + 0x1Fll + 017u;", false},
		{always, "ll = 1lul;", false},
		{always, "ll = 1lL;", false},
		{always, "ll = 1Ll;", false},
		{always, "ll = 1uu;", false},
		{always, "ll = 1llul;", false},
		{always, "ll = 1lll;", false},
		{always, "ll = 1ulu;", false},
		{always, "ll = 1uLl;", false},
		{always, "ll = 0x1lLu;", false},
	})
}

// TestCalledObject: what is called is a function, or a pointer to one (C11
// 6.5.2.2p1).
func TestCalledObject(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "i = f1(1) + fp(1) + (*fp)(1) + (**fp)(1) + (&f1)(1) + (*f1)(1) + (1 ? f1 : fp)(1) + (0, f1)(1);", false},
		{ok, "int (**gpp)(int) = &fp; i = (*gpp)(1) + gpp[0](1) + (**gpp)(1);", false},
		{ok, "struct m { int (*m)(int); int k; F *f; } v = { f1, 1, f1 }, *p = &v; i = v.m(1) + (*v.m)(1) + p->m(1) + v.f(1);", false},
		{ok, "F *g = f1; i = g(1) + (*g)(1) + ((int (*)(int))l)(1) + (*(F *)l)(1) + ((F *)l)(1);", false},
		{ok, "int (*ret(void))(int); i = ret()(1) + (*ret())(1);", false},
		{ok, "int (*arr[2])(int) = { f1, f1 }; i = arr[1](1) + (*arr)(1);", false},
		{ok, "i = noproto(1, 2) + (*noproto)() + (&noproto)(3);", false},
		{always, "i = i(1);", false},
		{always, "i = d();", false},
		{always, "i = ip();", false},
		{always, "i = vp();", false},
		{always, "i = a3();", false},
		{always, "struct s v; i = v();", false},
		{always, "int (**gpp)(int) = &fp; i = gpp(1);", false},
		{always, "int (***gppp)(int) = 0; i = (*gppp)(1);", false},
		{always, "i = E0();", false},
		{always, "i = 3(2);", false},
		{always, "i = \"abc\"();", false},
		{always, "i = f0()();", false},
		{always, "i = (f0())();", false},
		{always, "i = (*ip)();", false},
		{always, "i = ip[0]();", false},
		{always, "i = ((int)0)();", false},
		{always, "struct m { int (*m)(int); int k; } v = { f1, 1 }; i = v.k();", false},
		{always, "i = sizeof(f0()(2));", false},
		{always, "int par(int x) { return x(); }", true},
	})
}

// TestFlexibleArrayInit: a flexible array member is initialized, as an
// extension, in an object of static storage duration that is not part of
// another; a union has none.
func TestFlexibleArrayInit(t *testing.T) {
	const fs = "struct fs { int n; int a[]; }; struct fc { int n; char a[]; };\n" +
		"__extension__ struct in { int k; struct fs s; }; __extension__ union w { int k; struct fs s; };\n"
	checkSeverities(t, []sevTest{
		{ok, fs + "struct fs v = { 1 }; int f(void) { struct fs v = { 1 }, w = v; static struct fs x = { .n = 2 }; return v.n + w.n + x.n; }", true},
		{ok, fs + "__extension__ struct in v = { 1, { 2 } }; __extension__ struct fs arr[2] = { { 1 }, { 3 } };", true},
		{ok, fs + "__extension__ struct in v = { 1, { 2, { } } }; __extension__ struct fs arr[2] = { { 1, { } }, { 3, { } } };", true},
		{ok, fs + "__extension__ struct ic { int k; struct fc s; int z; } v = { 1, { 2, \"abc\" }, 3 }, w = { .s.a = \"abc\" }, x = { 1, { 2, { \"abc\" } } };", true},
		{ok, fs + "__extension__ union uc { struct fc s; char room[40]; } v = { { 2, \"abc\" } }, w = { 2, \"abc\" };", true},
		{ifPedantic, fs + "struct fs v = { 1, { 2, 3 } };", true},
		{ifPedantic, fs + "struct fs v = { 1, 2, 3 };", true},
		{ifPedantic, fs + "struct fs v = { .a[5] = 2 };", true},
		{ifPedantic, fs + "struct fc v = { 1, \"ab\" };", true},
		{ifPedantic, fs + "int f(void) { static struct fs v = { 1, { 2, 3 } }; return v.n; }", true},
		{ifPedantic, fs + "struct fs *p = &(struct fs){ 1, { 2, 3 } };", true},
		{always, fs + "int f(void) { struct fs v = { 1, { 2, 3 } }; return v.n; }", true},
		{always, fs + "int f(void) { struct fs v = { 1, 2 }; return v.n; }", true},
		{always, fs + "int f(void) { struct fs v = { 1, { } }; return v.n; }", true},
		{always, fs + "int f(void) { struct fs v = { .a = { 1 } }; return v.n; }", true},
		{always, fs + "int f(void) { struct fs v = { .a[0] = 1 }; return v.n; }", true},
		{always, fs + "int f(void) { struct fc v = { 1, \"ab\" }; return v.n; }", true},
		{always, fs + "int f(void) { struct fc v = { 1, \"\" }; return v.n; }", true},
		{always, fs + "int f(void) { struct fs *p = &(struct fs){ 1, { 2, 3 } }; return p->n; }", true},
		{always, fs + "int f(void) { static struct fs *p = &(struct fs){ 1, { 2, 3 } }; return p->n; }", true},
		{always, fs + "__extension__ struct in v = { 1, { 2, { 3 } } };", true},
		{always, fs + "__extension__ struct in v = { 1, 2, 3 };", true},
		{always, fs + "__extension__ struct fs arr[2] = { { 1, { 2 } }, { 3 } };", true},
		{always, fs + "union w v = { .s = { 2, { 3 } } };", true},
		{always, fs + "int f(void) { __extension__ struct in v = { 1, { 2, { 3 } } }; return v.k; }", true},
		{always, fs + "__extension__ struct in v = { .s.a[1] = 1 };", true},
		{always, fs + "__extension__ struct in v = { .s.a = { 1 } };", true},
		{always, fs + "__extension__ struct fc arr[2] = { { 1, \"abc\" }, { 2 } };", true},
		{always, fs + "__extension__ struct ic { int k; struct fc s; } arr[2] = { { 1, { 2, \"abc\" } } };", true},
		{always, fs + "__extension__ struct ic { int k; struct fc s; } v = { 1, { 2, { 'a' } } };", true},
		{always, fs + "int f(void) { __extension__ struct fs arr[2] = { { 1, { } }, { 2, { } } }; return arr[0].n; }", true},
		{always, fs + "int f(void) { __extension__ union uc { struct fc s; char room[40]; } v = { { 2, \"abc\" } }; return v.s.n; }", true},
		{always, "union fu { int n; int a[]; };", true},
	})
}

// TestJumpIntoTypedefScope: a jump does not enter the scope of an identifier
// with a variably modified type, which a typedef name is too (C11 6.8.6.1p1,
// 6.8.4.2p2). A type name in an expression declares nothing.
func TestJumpIntoTypedefScope(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "int f(int n) { typedef int T[n]; goto m; m: return sizeof(T); }", true},
		{ok, "int f(int n) { goto m; { typedef int T[n]; } m: return n; }", true},
		{ok, "int f(int n) { goto m; typedef int T[3]; m: return sizeof(T); }", true},
		{ok, "int f(int n) { m: ; typedef int T[n]; if (n--) goto m; return sizeof(T); }", true},
		{ok, "int f(int n) { goto m; n = sizeof(int[n]) + sizeof(*(int (*)[n])0) + _Alignof(char[n]); m: return n; }", true},
		{ok, "int f(int n) { goto m; for (int i = sizeof(int[n]); i; i--) ; if (sizeof(int[n])) n++; m: return n; }", true},
		{ok, "int f(int n) { switch (n) { case 0: { typedef int T[n]; } default: return 1; } return 0; }", true},
		{ok, "int f(int n) { switch (n) { case 0: n = sizeof(char[n]); case 1: n += sizeof(*(int (*)[n])0); default: return 1; } return 0; }", true},
		{ok, "int f(int n, int a[n][n]) { if (n) goto m; n++; m: return sizeof a[0]; }", true},
		{always, "int f(int n) { goto m; typedef int T[n]; m: return 0; }", true},
		{always, "int f(int n) { goto m; typedef int (*T)[n]; m: return 0; }", true},
		{always, "int f(int n) { goto m; typedef int T[n], U; m: return 0; }", true},
		{always, "int f(int n) { goto m; typedef __typeof(int[n]) T; m: return 0; }", true},
		{always, "int f(int n) { goto m; { typedef int T[n]; m: return sizeof(T); } }", true},
		{always, "int f(int n) { switch (n) { case 0: ; typedef int T[n]; default: return 1; } return 0; }", true},
		{always, "int f(int n) { switch (n) { typedef int T[n]; default: return 1; } return 0; }", true},
	})
}

// TestJumpIntoStatementExpression: gcc lets a jump leave a statement
// expression, not enter one.
func TestJumpIntoStatementExpression(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "int f(int n) { return __extension__ ({ goto l; l: 1; }) + __extension__ ({ m: if (n--) goto m; 1; }); }", true},
		{ok, "int f(int n) { int x = __extension__ ({ goto l; 1; }); l: return x; }", true},
		{ok, "int f(int n) { l: return __extension__ ({ if (n--) goto l; 1; }); }", true},
		{ok, "int f(int n) { return __extension__ ({ int y = ({ if (n--) goto m; 1; }); m: y; }); }", true},
		{ok, "int f(int n) { return __extension__ ({ switch (n) { case 1: n++; default: n--; } n; }); }", true},
		{ok, "int f(int n) { switch (n) { case 1: return __extension__ ({ switch (n) { case 2: n++; } n; }); } return 0; }", true},
		{ok, "int f(int n) { __extension__ void *p = &&l; (void)p; return __extension__ ({ l: 1; }); }", true},
		{always, "int f(int n) { goto l; return ({ l: 1; }); }", true},
		{always, "int f(int n) { if (n) return ({ l: 1; }); goto l; }", true},
		{always, "int f(int n) { return ({ int y = ({ m: 1; }); if (n--) goto m; y; }); }", true},
		{always, "int f(int n) { goto l; n = sizeof(char[({ l: 2; })]); return n; }", true},
		{always, "int f(int n) { goto l; for (int i = ({ l: 1; }); i; i--) ; return 0; }", true},
		{always, "int f(int n) { switch (n) { case 1: return ({ case 2: 1; }); } return 0; }", true},
		{always, "int f(int n) { switch (n) { case 1: return ({ default: 1; }); } return 0; }", true},
		{always, "int f(int n) { switch (n) { case 1: return ({ int y = ({ case 2: 1; }); y; }); } return 0; }", true},
	})
}

// TestNoreturnSpecifier: _Noreturn is a function specifier (C11 6.7.4), among
// the declaration specifiers of a function and nowhere else. The words that
// headers spell it and its relatives with are names like any other.
func TestNoreturnSpecifier(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "_Noreturn void g(void); void _Noreturn g(void); _Noreturn _Noreturn void g(void); static _Noreturn void h(void) { for (;;) ; }", true},
		{ok, "_Noreturn void g(void); g();", false},
		{ok, "int noreturn = 3, __noreturn = 4, __noreturn__, __always_inline, __always_inline__, __noinline__, __BEGIN_DECLS, __END_DECLS;", true},
		{ok, "struct n { int noreturn; } v; int g(int noreturn, int __noreturn) { return noreturn + __noreturn + v.noreturn; }", true},
		{ifPedantic, "_Noreturn int x;", true},
		{ifPedantic, "_Noreturn void (*gp)(void);", true},
		{ifPedantic, "typedef _Noreturn void G(void);", true},
		{ifPedantic, "int g(_Noreturn int a) { return a; }", true},
		{ifPedantic, "_Noreturn int y = 1;", false},
		{always, "_Noreturn;", true},
		{always, "int g(int a) _Noreturn { return a; }", true},
		{always, "int g(int a _Noreturn) { return a; }", true},
		{always, "struct n { _Noreturn int a; };", true},
		{always, "i = sizeof(_Noreturn int);", false},
		{always, "i = (_Noreturn int)1;", false},
		{always, "i = i _Noreturn + 1;", false},
	})
}

// TestExtensionKeyword: __extension__ stands in front of a declaration or of
// a cast expression, and nowhere else. gcc gives no diagnostic of -Wpedantic
// or -Wpointer-arith for what it stands in front of; what gcc reports without
// being asked is reported there too.
func TestExtensionKeyword(t *testing.T) {
	const fs = "struct fs { int n; int a[]; };\n"
	checkSeverities(t, []sevTest{
		{ok, "__extension__ int g(int a) { return a; } __extension__ __extension__ int x; __extension__ typedef long long L; __extension__;", true},
		{ok, "struct n { __extension__ int a; __extension__ union { int b; float c; }; }; enum en { A = __extension__ 1 }; int arr[__extension__ 2];", true},
		{ok, "__extension__ int b = i; __extension__ i++; if (i) __extension__ i++; lab: __extension__ i--; for (__extension__ int k = 0; k < i; k++) ;", false},
		{ok, "i = __extension__ i + 1; i = __extension__ (i + 1); i = i + __extension__ 1; i = -__extension__ i; i = __extension__ -i;", false},
		{ok, "i = __extension__ sizeof i; i = __extension__ __extension__ i; i = i ? __extension__ 1 : __extension__ 2; i = f1(__extension__ i);", false},
		{always, "int g(int a) __extension__ { return a; }", true},
		{always, "int __extension__ x;", true},
		{always, "int x __extension__;", true},
		{always, "struct n { int __extension__ a; };", true},
		{always, "int g(__extension__ int a) { return a; }", true},
		{always, "i = i __extension__ + 1;", false},
		{always, "__extension__;", false},
		{always, "__extension__ return;", false},
		{always, "i = sizeof(__extension__ int);", false},
		{always, "i = (__extension__ int)i;", false},

		{ifPedantic, "i = vp == fp;", false},
		{ok, "i = __extension__ (vp == fp);", false},
		{ok, "__extension__ int k = vp == fp;", false},
		{ok, "__extension__ int g(void) { return vp == fp; }", true},
		{ifPedantic, "i = __extension__ (i ? 1 : 2) + (vp == fp);", false},
		{ifPedantic, "__extension__ int k = 1; i = k + (vp == fp);", false},
		{ifPedantic, "__extension__ int g(void) { return 1; } int h(void) { return vp == fp; }", true},
		{ifPedantic, "struct n { __extension__ int a; int b; } v; int g(void) { return vp == fp; }", true},
		{ifPedantic, fs + "struct fs v = { 1, { 2 } };", true},
		{ok, fs + "__extension__ struct fs v = { 1, { 2 } };", true},
		{ifPedantic, fs + "__extension__ struct fs v = { 1, { 2 } }; struct fs w = { 1, { 2 } };", true},
		{ok, "i = __extension__ (vp + 1 != 0); i = sizeof(__extension__ (vp + 1)); i = __extension__ sizeof(void);", false},
		{ok, "i = __extension__ ({ void *q = vp; q + 1 != 0; });", false},
		{ifPedantic, "i = __extension__ (vp + 1 != 0) + (vp + 1 != 0);", false},
		{ifPedantic, "i = sizeof(void) + __extension__ sizeof(void);", false},
		{ifPedantic, "for (__extension__ void *q = 0; q + 1 == 0;) ;", false},
		{ok, "for (__extension__ void *q = 0; q == 0; __extension__ (q = q + 1)) ;", false},
		{ok, "i = (__extension__ (i ? (void)0 : 1), 0);", false},
		{ok, "i = __extension__ (ip < 0);", false},

		// Not of -Wpedantic: reported as without __extension__.
		{ifPedantic, "i = __extension__ (ip == up);", false},
		{ifPedantic, "i = __extension__ (ip == i);", false},
		{ifPedantic, "__extension__ inline int x;", true},
		{ifPedantic, "__extension__ _Noreturn int x;", true},
		{ifPedantic, "__extension__ char *s = \"\\q\";", true},
	})
}

// TestRegisterArray: an array declared register, or in an object declared
// register, has no address, so it cannot become a pointer to its first
// element (C11 6.3.2.1p3; an error in gcc). Subscripting it is all that is
// left, which ISO C does not have either.
func TestRegisterArray(t *testing.T) {
	const ra = "register int ra[3]; register int rm[2][3]; register struct { int m[3]; int k; } rs; "
	checkSeverities(t, []sevTest{
		{ok, ra + "i = sizeof ra + sizeof rm + sizeof rs.m + rs.k; __typeof__(ra) copy; (void)copy;", false},
		{ok, ra + "i = _Alignof(int[3]) + sizeof(__typeof__(rs.m));", false},
		{ifPedantic, ra + "i = sizeof rm[1];", false},
		{ok, "register int ri[3] = {1, 2, 3}; register char rc[4] = \"abc\";", false},
		{ok, "void g(register int p[3]) { int *q = p; q = p + 1; (void)q; }", true},
		{ifPedantic, ra + "i = ra[0];", false},
		{ifPedantic, ra + "ra[1] = i;", false},
		{ifPedantic, ra + "i = rm[1][1];", false},
		{ifPedantic, ra + "i = rs.m[1];", false},
		{ifPedantic, ra + "i = 2[ra];", false},
		{always, ra + "ip = ra;", false},
		{always, ra + "ip = ra + 1;", false},
		{always, ra + "i = *ra;", false},
		{always, ra + "i = sizeof(ra + 0);", false},
		{always, ra + "ip = &ra[0];", false},
		{always, ra + "ip = rm[1];", false},
		{always, ra + "ip = rs.m;", false},
		{always, ra + "f1(ra);", false},
		{always, ra + "if (ra) ;", false},
		{always, ra + "(void)ra;", false},
		{always, ra + "i = ra == 0;", false},
		{always, ra + "__auto_type q = ra; (void)q;", false},
		{always, "register char rc[4] = \"abc\"; i = *rc;", false},
	})
}

// TestArrayStatic: "static" between the brackets of an array parameter comes
// once and with the size (C11 6.7.6.3p7).
func TestArrayStatic(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "void g(int a[static 3], int b[const static 3], int c[static const 3], int d[const], int e[const restrict volatile]);", true},
		{ok, "void g(int a[static 3]) { } void h(int n, int a[static n]) { }", true},
		{always, "void g(int a[static]);", true},
		{always, "void g(int a[static const]);", true},
		{always, "void g(int a[const static]);", true},
		{always, "void g(int a[static static 3]);", true},
		{always, "void g(int a[static const static 3]);", true},
		{always, "void g(int a[static -1]);", true},
		{always, "void g(int [static]);", true},
		{always, "void g(int a[3][static 4]);", true},
		{always, "int a[static 3];", true},
	})
}

// TestArrayStar: "[*]" stands in a declaration that is not a definition only
// (C11 6.7.6.2p4); a prototype inside the definition's parameters is one.
func TestArrayStar(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "void g(int a[*]); void h(int n, int a[n][*]); int k(int a[*]), m(int b);", true},
		{ok, "void g(int a[*]); void g(int a[]) { }", true},
		{ok, "void g(void (*h)(int a[*])) { }", true},
		{ok, "int (*g(int a))(int b[*]) { return 0; }", true},
		{ok, "void g(int a[sizeof(int (*)(int b[*]))]) { }", true},
		{ok, "void g(void) { void h(int a[*]); int k = sizeof(int (*)(int a[*])); (void)k; }", true},
		{ok, "void g(int a[const *]); void h(int [const volatile *]), k(int n, int a[const *][*]), m(int a[const *][3]);", true},
		{ok, "void g(int a[const *]); void g(int *const a) { }", true},
		{ok, "void g(int *a, int b[const *a], int c[static *a]) { }", true},
		{ok, "void g(void (*h)(int a[const *])) { } int (*k(int a[const *]))[3];", true},
		{always, "void g(int a[const *]) { }", true},
		{always, "void g(a) int a[const *]; { }", true},
		{always, "void g(int a[static *]);", true},
		{always, "void g(int a[static const *]);", true},
		{always, "void g(int a[const static *]);", true},
		{always, "void g(int a[3][const *]);", true},
		{always, "void g(int (*a)[const *]);", true},
		{always, "int a[const *];", true},
		{always, "int i = sizeof(int [const *]);", true},
		{always, "void g(int a[*]) { }", true},
		{always, "void g(int a[3][*]) { }", true},
		{always, "void g(int (*a)[*]) { }", true},
		{always, "void g(int n, int a[*]) { }", true},
		{always, "void g(a) int a[*]; { }", true},
		{always, "int (*g(int a[*]))(int b) { return 0; }", true},
	})
}

// TestScalarExcess: a scalar takes one initializer (C11 6.7.9p11). gcc drops
// the others with a warning that -pedantic-errors makes an error; braces
// around braces are its own warning only.
func TestScalarExcess(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "int x = {1}; int *p = {0}; double d = {1.5}; int y = {{1}};", true},
		{ok, "int x = {1}; int *q = {&x}; (void)q;", false},
		{ifPedantic, "int x = {1, 2};", true},
		{ifPedantic, "int *p = {0, 0};", true},
		{ifPedantic, "double d = {1.0, 2.0};", true},
		{ifPedantic, "struct xs { int a; } *q = {{{0, 0}}};", true},
		{ifPedantic, "int x = {1, 2}; (void)x;", false},
		{ifPedantic, "struct xs { int a; int *p; } v = {{1, 2}, {0, 0}};", true},
		{ifPedantic, "double _Complex z = {1.0, 2.0};", true},
		{ifPedantic, "int x = {1, &x};", true},
		{always, "int x = {1, nosuch};", true},
	})
}

// TestExcessElements: an initializer with more values than the object has
// members (C11 6.7.9p2). gcc drops each with a warning that -pedantic-errors
// makes an error. The values dropped must still be expressions, and a struct
// or union takes none in braces.
func TestExcessElements(t *testing.T) {
	const types = "struct xs { int a, b; }; union xu { int a; char c; }; struct xn { struct xs in; int k; }; "
	checkSeverities(t, []sevTest{
		{ok, "int a[2] = {1, 2}; int m[2][2] = {1, 2, 3, 4}; int n[2][2] = {{1}, 2, 3};", true},
		{ok, types + "struct xs v = {1, 2}; struct xn n = {1, 2, 3}; struct xn o = {{1}, 3}; union xu xv = {1};", true},
		{ifPedantic, "int a[2] = {1, 2, 3};", true},
		{ifPedantic, "int a[2] = {1, 2, 3}; (void)a;", false},
		{ifPedantic, "static int a[2] = {1, 2, 3}; (void)a;", false},
		{ifPedantic, "ip = (int[1]){1, 2};", false},
		{ifPedantic, "int a[2] = {[1] = 1, 2, [0] = 7};", true},
		{ifPedantic, "int a[2][2] = {{1, 2, 3}};", true},
		{ifPedantic, "int a[2][2] = {{1}, {2}, {3}};", true},
		{ifPedantic, "int a[1] = {1, {2, 3}};", true},
		{ifPedantic, "int a[1] = {1, f1(1)};", true},
		{ifPedantic, "int a[1] = {1, \"s\"};", true},
		{ifPedantic, "char *a[1] = {\"a\", \"b\"};", true},
		{ifPedantic, "int z[0] = {1};", true},
		{ifPedantic, types + "struct xs v = {1, 2, 3};", true},
		{ifPedantic, types + "struct xs v = {.b = 1, 2, .a = 9};", true},
		{ifPedantic, types + "struct xs v = {1, 2, 3}; (void)v;", false},
		{ifPedantic, types + "struct xn n = {{1, 2, 3}, 4};", true},
		{ifPedantic, types + "struct xn n = {1, 2, 3, 4};", true},
		{ifPedantic, types + "struct xs v[1] = {{1, 2}, {3, 4}};", true},
		{ifPedantic, types + "union xu xv = {1, 2};", true},
		{ifPedantic, types + "union xu xv = {.c = 1, 2};", true},
		{ifPedantic, "struct xe {}; struct xw { int a; struct xe e; int b; } w = {1, 2, 3};", true},
		{ifPedantic, "struct xz { int a; int z[0]; int b; } w = {1, 2, 3};", true},
		{always, "int a[2] = {1, 2, nosuch};", true},
		{always, "int a[2] = {1, 2, [5] = 3};", true},
		{always, "int a[1] = {1, .x = 2};", true},
		{always, types + "struct xs v = {1, 2, {3}};", true},
		{always, types + "struct xs v = {1, 2, [0] = 3};", true},
		{always, types + "union xu xv = {1, {2}};", true},
		{always, "struct xe {} e = {{}};", true},
	})
}

// TestExcessElementsRun: what the initializers of testdata/init_excess.c leave
// in their objects is what gcc's program prints, and the warnings are gcc's,
// one for each value dropped.
func TestExcessElementsRun(t *testing.T) {
	checkGccProgram(t, "testdata/init_excess.want", "testdata/init_excess.c")
	checkGccWarnings(t, "init_excess")
}

// checkGccWarnings compiles testdata/<name>.c and requires the warnings that
// testdata/<name>.warnings has, as warningLines gives them; GASTON_CHECK_GCC=1
// requires them of gcc too.
func checkGccWarnings(t *testing.T, name string, opts ...string) {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name + ".warnings")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.TrimSpace(string(data))
	src, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, compiler := range compilers {
		args := append(append([]string{}, opts...), "-c", "-o", filepath.Join(t.TempDir(), "t.o"), name+".c")
		got := runIn(t, src, compiler, args...)
		if got.status != 0 {
			t.Fatalf("%s: %s", compiler, got.stderr)
		}
		if warns := strings.Join(warningLines(got.stderr, name+".c"), "\n"); warns != want {
			t.Errorf("%s: warnings\n%s", compiler, firstDifference(warns, want))
		}
	}
}

// TestStringElementType: a character string literal initializes an array of
// char, signed char or unsigned char, and a wide one an array of the type of
// its own elements, which is unsigned for all three kinds on AArch64
// (C11 6.7.9p14 and p15).
func TestStringElementType(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "char xa[] = \"ab\"; signed char xb[] = \"ab\"; unsigned char xc[3] = \"ab\"; const char xd[] = u8\"ab\";", true},
		{ok, "unsigned xa[] = L\"ab\"; unsigned xb[] = U\"ab\"; unsigned short xc[] = u\"ab\"; const unsigned xd[3] = L\"ab\";", true},
		{ok, "typedef unsigned W; W xa[] = L\"ab\"; enum xe { A } xb[] = L\"ab\";", true},
		{ok, "struct xs { unsigned xw[3]; char xc[2]; } xv = {L\"ab\", \"c\"}; unsigned xa[2][3] = {L\"ab\", {L\"cd\"}};", true},
		{ok, "unsigned xa[] = L\"ab\"; char xb[] = \"ab\"; (void)xa; (void)xb;", false},
		{always, "int xa[] = L\"ab\";", true},
		{always, "int xa[3] = U\"ab\";", true},
		{always, "short xa[] = u\"ab\";", true},
		{always, "unsigned xa[] = u\"ab\";", true},
		{always, "unsigned short xa[] = L\"ab\";", true},
		{always, "_Bool xa[] = \"ab\";", true},
		{always, "enum xe { A = -1 } xa[] = L\"ab\";", true},
		{always, "char xa[] = L\"ab\";", true},
		{always, "unsigned xa[] = \"ab\";", true},
		{always, "struct xs { int xw[3]; } xv = {L\"ab\"};", true},
		{always, "int xa[] = L\"ab\"; (void)xa;", false},
	})
}

// TestStringTooLong: a string literal with more characters than the array
// has elements, not counting its terminating zero (C11 6.7.9p2). gcc cuts it
// with a warning that -pedantic-errors makes an error.
func TestStringTooLong(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "char xs[3] = \"abc\"; char xt[4] = \"abc\"; unsigned xw[2] = L\"ab\"; char xm[2][2] = {\"ab\", \"cd\"};", true},
		{ifPedantic, "char xs[2] = \"abc\";", true},
		{ifPedantic, "char xs[2] = {\"abc\"};", true},
		{ifPedantic, "char xs[2] = \"abc\"; (void)xs;", false},
		{ifPedantic, "static char xs[2] = \"abc\"; (void)xs;", false},
		{ifPedantic, "cp = (char[2]){\"abc\"};", false},
		{ifPedantic, "unsigned char xs[1] = \"ab\"; signed char xt[1] = \"ab\";", true},
		{ifPedantic, "unsigned short xw[2] = u\"abc\"; unsigned xv[1] = U\"ab\";", true},
		{ifPedantic, "char xs[2][2] = {\"abc\", \"de\"};", true},
		{ifPedantic, "struct xt { char n[2]; int k; } xv = {\"xyz\", 5};", true},
	})
}

// TestStringTooLongRun: the arrays of testdata/init_string_long.c hold the
// characters that fit, as gcc's do, and each warning names the type of the
// elements as gcc names it.
func TestStringTooLongRun(t *testing.T) {
	checkGccProgram(t, "testdata/init_string_long.want", "testdata/init_string_long.c")
	checkGccWarnings(t, "init_string_long")
}

// TestCompoundLiteralBound: an array whose initializer is a compound literal
// has its elements, which may be none; testdata/array_no_elements.c has the
// other ways to an array without elements too.
func TestCompoundLiteralBound(t *testing.T) {
	checkGccProgram(t, "testdata/array_no_elements.want", "testdata/array_no_elements.c")
}

// TestVoidInitializer: a void expression is no value for a member of an
// aggregate either (C11 6.3.2.2): gcc's "void value not ignored as it ought
// to be". A value that is dropped as excess is not looked at for this.
func TestVoidInitializer(t *testing.T) {
	const decls = "void xvf(void); struct xs { int a; double d; int *p; struct xin { int x; } in; int bf : 3; }; union xu { int a; double d; }; "
	checkSeverities(t, []sevTest{
		{ok, decls + "int xa[2] = {f1(1), 1}; struct xs xv = {.a = f0()}; (void)xa; (void)xv;", false},
		{always, decls + "int xa[2] = {xvf(), 1};", false},
		{always, decls + "struct xs xv = {.a = xvf()};", false},
		{always, decls + "struct xs xv = {1, xvf()};", false},
		{always, decls + "struct xs xv = {1, 2, xvf()};", false},
		{always, decls + "struct xs xv = {1, 2, 0, xvf()};", false},
		{always, decls + "struct xs xv = {1, 2, 0, {xvf()}};", false},
		{always, decls + "struct xs xv = {.bf = xvf()};", false},
		{always, decls + "union xu xv = {xvf()};", false},
		{always, decls + "double xa[1] = {(void)0};", false},
		{always, decls + "int *xa[1] = {xvf()};", false},
		{always, decls + "struct xs xa[1] = {xvf()};", false},
		{always, decls + "_Bool xa[1] = {xvf()};", false},
		{always, decls + "int xa[1] = {[0] = xvf()};", false},
		{always, decls + "int xa[2] = {[0 ... 1] = xvf()};", false},
		{always, decls + "i = (struct xs){xvf()}.a;", false},
		{always, decls + "static int xa[1] = {xvf()};", false},
		{always, decls + "int xk = {xvf()};", false},
		{always, "int xa[1] = {(void)0};", true},
		{always, "struct xs { int a; } xv = {(void)0};", true},
		{ifPedantic, decls + "int xa[1] = {1, (void)0}; (void)xa;", false},
	})
}

// TestInitDataLimit: an initializer cannot make its object larger than any
// object is, and an object with static storage takes at most 4 GiB of
// initialized data: gaston says so where it used to fail on the allocation of
// the bytes ("makeslice: len out of range", an index out of range, or all the
// memory of the machine). gcc 13 has the type's limit only where the bound is
// written; of an object that its initializer makes larger it warns at most
// (-Wlarger-than=) and then writes the bytes, so there is no gcc column here.
func TestInitDataLimit(t *testing.T) {
	const large, data = "larger than any object", "bytes of initialized data"
	for _, c := range []struct{ src, want string }{
		{"static int a[] = { [0x1ffffffffffffffe] = 1 };", data},
		{"static int a[] = { [0x1fffffffffffffff] = 1 };", large},
		{"static char a[] = { [0x7ffffffffffffffe] = 1 };", data},
		{"static char a[] = { [0x7fffffffffffffff] = 1 };", large},
		{"int a[] = { [0x4000000000000000] = 1, 2 };", large},
		{"int a[] = { [0x1ffffffffffffffe] = 1, 2 };", large},
		{"int a[] = { [0x100000000] = 1 };", data},
		{"int a[] = { [0x7fffffff ... 0x100000000] = 1 };", data},
		{"char a[0x100000001] = { 1 };", data},
		{"char a[0x7fffffffffffffff] = \"x\";", data},
		{"char a[][0x80000000] = { \"a\", \"b\", \"c\" };", data},
		{"struct s { char a[0x100000000]; int b; } x = { .b = 1 };", data},
		{"struct s { int n; char t[]; } x = { 1, { [0x100000000] = 1 } };", data},
		{"struct s { int n; char t[]; } x = { 1, { [0x7ffffffffffffffa] = 1 } };", data},
		{"struct s { int n; char t[]; } x = { 1, { [0x7ffffffffffffffb] = 1 } };", large},
		{"struct s { int n; char t[]; } x = { 1, { [0x7ffffffffffffffa] = 1, 2 } };", large},
		{"void f(void) { static int a[] = { [0x100000000] = 1 }; }", data},
		{"void f(void) { char a[] = { [0x7fffffffffffffff] = 1 }; }", large},
		{"int *p = (int[]){ [0x100000000] = 1 };", data},
		// Nothing is written for these.
		{"unsigned long n = sizeof (char[]){ [0x7ffffffffffffffe] = 1 };", ""},
		{"char a[0x7fffffffffffffff]; extern int b[0x1fffffffffffffff];", ""},
		{"int a[] = { [0x10000] = 1 }; char b[0x100000] = \"x\"; struct s { int n; char t[]; } x = { 1, { [0x1000] = 1 } };", ""},
	} {
		msg := compileErrorAll(t, c.src)
		if c.want == "" && msg != "" || c.want != "" && !strings.Contains(msg, c.want) {
			t.Errorf("%s\n\t%q, want %q", c.src, msg, c.want)
		}
	}
}

// TestWeakAddressConstant: the address of a weak symbol that no declaration
// so far defines is a constant, and whether it is null is not: the linker
// makes it null if nothing defines the symbol. gcc refuses an initializer
// that needs to know, "initializer element is not constant"; gaston stored
// what holds for a symbol that is defined.
func TestWeakAddressConstant(t *testing.T) {
	const weak = "extern int xw __attribute__((weak)); void xwf(void) __attribute__((weak)); " +
		"int xwd __attribute__((weak)) = 1; void xwfd(void) __attribute__((weak)); void xwfd(void) {} "
	checkSeverities(t, []sevTest{
		{ok, weak + "_Bool xb = &xwd; int xn = &xwd == 0, xm = xwfd == 0, xk = !&xwd;", true},
		{ok, weak + "int xn = &xw == &i, xm = &xw == &xw; long xk = &xw - &xw, xq = (long)&xw + 4; int *xp = &xw; void (*xf)(void) = xwf;", true},
		{ok, weak + "int xn = &xw || 1, xm = &xw && 0, xk = 1 || &xw, xj = 0 && &xw, xh = 1 ? 2 : &xw == 0, xg = sizeof(&xw == 0);", true},
		{always, weak + "int xn = &xw == 0;", true},
		{always, weak + "int xn = &xw != 0;", true},
		{always, weak + "int xn = 0 == &xw;", true},
		{always, weak + "int xn = xwf == 0;", true},
		{always, weak + "int xn = !&xw;", true},
		{always, weak + "int xn = !xwf;", true},
		{always, weak + "int xn = &xw ? 1 : 2;", true},
		{always, weak + "int xn = &xw && 1;", true},
		{always, weak + "int xn = &xw || 0;", true},
		{always, weak + "int xn = 1 && xwf;", true},
		{always, weak + "int xn = 0 || &xw;", true},
		{always, weak + "int xn = (long)&xw == 0;", true},
		{always, weak + "int xn = (_Bool)&xw;", true},
		{always, weak + "static _Bool xb = &xw;", true},
		{always, weak + "static _Bool xb = xwf;", true},
		{always, weak + "struct xs { _Bool b : 1; } xv = { &xw };", true},
		{always, weak + "double xd = (double)(&xw != 0);", true},
		{always, weak + "int xn = &xw == (int *)0 ? 1 : 2;", true},
		{always, "extern int xw __attribute__((weak)); static int xn = &xw == 0;", false},
		{ok, "extern int xw __attribute__((weak)); int xn = &xw == 0; _Bool xb = &xw; (void)xn; (void)xb;", false},
	})
}

// TestWeakAddressConstantRun: the constants that remain with weak symbols
// have gcc's values, and the tests that are no constants give at run time
// what they give in gcc's program, where nothing defines the symbols.
func TestWeakAddressConstantRun(t *testing.T) {
	checkGccProgram(t, "testdata/weak_addr_const.want", "testdata/weak_addr_const.c")
}

// TestAddressIdentities: gcc folds an operation on an address held in an
// integer where the operation leaves the address as it is ("x * 1", "x | 0")
// or the other operand decides alone ("x * 0"), and it knows that an address
// inside an object is not null. The rest stays no constant.
func TestAddressIdentities(t *testing.T) {
	const decls = "int xg, xh[4]; double _Complex xz; struct xs { int a, b; } xv; "
	checkSeverities(t, []sevTest{
		{ok, decls + "long xa = (long)&xg * 1, xb = 1 * (long)&xg, xc = (long)&xg | 0, xd = (long)&xg ^ 0, xe = (long)&xg & -1;", true},
		{ok, decls + "long xa = (long)&xg / 1, xb = (long)&xg << 0, xc = (long)&xg >> 0, xd = +(long)&xg, xe = (long)&xg % 1;", true},
		{ok, decls + "long xa = (long)&xg * 0, xb = 0 & (long)&xg, xc = -1 | (long)&xg, xd = 0 / (long)&xg, xe = 0 << (long)&xg;", true},
		{ok, decls + "int *xp = (int *)((long)&xg * 1); long xa = (long)&xg * 1 + 4, xb = (long)&xg + 0 * (long)&xh; unsigned long xc = (unsigned long)&xg * 1u;", true},
		{ok, decls + "int xa = &__real__ xz == 0, xb = &__imag__ xz != 0, xc = &xv.b == 0, xd = &xh[1] != 0, xe = 0 == &xv.b;", true},
		{ok, decls + "int xa = \"abc\" + 1 == 0, xb = (long)&xh[1] == 0, xc = (long)&xg + 4 == 4, xd = ((long)&xg | 0) == 0;", true},
		{ok, "static int xg, xh[4]; static long xa = (long)&xg * 1; static int xb = &xh[1] != 0; (void)xa; (void)xb;", false},
		{ifPedantic, "static int xa = &&xl - &&xm == 0, xb = &&xl - &&xm + 4 == 4, xc = 0 != &&xl - &&xm, xd = (&&xl - &&xm) * 1 == 0; xl: xm: (void)(xa + xb + xc + xd);", false},
		{always, "static int xa = &&xl - &&xm == 4; xl: xm: (void)xa;", false},
		{always, decls + "long xa = (long)&xg * 2;", true},
		{always, decls + "long xa = (long)&xg / 2;", true},
		{always, decls + "long xa = (long)&xg | 1;", true},
		{always, decls + "long xa = (long)&xg << 1;", true},
		{always, decls + "long xa = 1 << (long)&xg;", true},
		{always, decls + "long xa = 1 / (long)&xg;", true},
		{always, decls + "long xa = -(long)&xg;", true},
		{always, decls + "long xa = ~(long)&xg;", true},
		{always, decls + "long xa = (long)&xg * 1 * 2;", true},
		{always, decls + "int xa = (long)&xg == 4;", true},
		{always, decls + "double *xp = &__imag__ xz;", true},
	})
}

// TestAddressIdentitiesRun: the constants of testdata/addr_const_identity.c
// are the addresses and numbers that gcc's program has.
func TestAddressIdentitiesRun(t *testing.T) {
	checkGccProgram(t, "testdata/addr_const_identity.want", "testdata/addr_const_identity.c")
}

// TestVoidParameter: "(void)" says that a function has no parameters only as
// the type void itself, unnamed and alone (C11 6.7.6.3p10): with a qualifier
// or "register" gcc has "'void' as only parameter may not be qualified".
func TestVoidParameter(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "void xf(void); typedef void XV; void xg(XV); void xh(void (void)); void xk(const void *); void xm(XV) { }", true},
		{always, "void xf(const void);", true},
		{always, "void xf(volatile void);", true},
		{always, "void xf(register void);", true},
		{always, "void xf(_Atomic void);", true},
		{always, "typedef const void XCV; void xf(XCV);", true},
		{always, "typedef void XV; void xf(const XV) { }", true},
		{always, "void (*xp)(const void);", true},
		{always, "i = sizeof(void (*)(volatile void));", false},
		{always, "void xf(void x) { }", true},
		{always, "void xf(void, int);", true},
		{always, "void xf(int, void);", true},
		{always, "void xf(void, ...);", true},
	})
}

// TestForwardEnumRun: an enum defined after it was referred to (GNU C)
// completes what was declared with it; testdata/enum_forward.c prints what
// gcc's program prints.
func TestForwardEnumRun(t *testing.T) {
	checkGccProgram(t, "testdata/enum_forward.want", "testdata/enum_forward.c")
}

// TestIncompleteEnum: an enum that is referred to and never defined has no
// size and no values: gcc has "invalid use of undefined type 'enum xie'",
// "invalid application of 'sizeof' to incomplete type", "conversion to
// incomplete type". Its address and pointers to it are fine. The reference
// itself is GNU C, which -pedantic-errors rejects.
func TestIncompleteEnum(t *testing.T) {
	const decls = "enum xie *xep, *xep2; extern enum xie xeo; enum xie xfe(void); void xg(enum xie); "
	checkSeverities(t, []sevTest{
		{ifPedantic, decls + "__typeof__(*xep) *xq; void xf(void) { &*xep; &xeo; (void)(xep < xep2); xep = xep2; xq = &xeo; }", true},
		{ifPedantic, decls + "enum xie { XA, XB }; int xf(void) { xg(xfe()); return *xep + xeo + sizeof xeo + sizeof(enum xie) + (xep - xep2) + xep[1] + (enum xie)1; }", true},
		{always, decls + "void xf(void) { *xep; }", true},
		{always, decls + "void xf(void) { (void)*xep; }", true},
		{always, decls + "void xf(void) { xep + 1; }", true},
		{always, decls + "void xf(void) { 1 + xep; }", true},
		{always, decls + "void xf(void) { xep++; }", true},
		{always, decls + "void xf(void) { --xep; }", true},
		{always, decls + "void xf(void) { xep += 1; }", true},
		{always, decls + "void xf(void) { xep - xep2; }", true},
		{always, decls + "void xf(void) { xep[1]; }", true},
		{always, decls + "void xf(void) { &xep[1]; }", true},
		{always, decls + "void xf(void) { sizeof xeo; }", true},
		{always, decls + "void xf(void) { sizeof *xep; }", true},
		{always, decls + "void xf(void) { sizeof(enum xie); }", true},
		{always, decls + "void xf(void) { _Alignof(enum xie); }", true},
		{always, decls + "void xf(void) { (enum xie)1; }", true},
		{always, decls + "void xf(void) { xfe(); }", true},
		{always, decls + "void xf(void) { (void)xfe(); }", true},
	})
}

// TestForwardEnumPosition: an enum that is referred to before its definition
// is incomplete up to the definition, and what uses its size or a value of it
// in front of that is refused as if the definition never came: gcc "invalid
// use of undefined type 'enum xie'", "'xeo' has an incomplete type 'enum
// xie'", "invalid application of 'sizeof' to incomplete type". The statement
// or declaration that holds the definition sees the type complete, and so
// does all that follows in the scope.
func TestForwardEnumPosition(t *testing.T) {
	const decls = "enum xie *xep, *xep2; extern enum xie xeo; enum xie xfe(void); void xg(enum xie); "
	const def = " enum xie { XA, XB };"
	const use = " int xh(void) { return *xep + xeo; }"
	const block = "void xf(void) { enum xie *xq = 0; extern enum xie xeo; "
	checkSeverities(t, []sevTest{
		{ifPedantic, decls + "void xf(void) { &xeo; (void)(xep < xep2); xep = &xeo; }" + def + " int xh(void) { xg(xfe()); return *xep + xeo + sizeof xeo; }", true},
		{ifPedantic, decls + "int xa[sizeof(enum xie { XA, XB })];" + use, true},
		{ifPedantic, decls + "int xa = (int)sizeof(enum xie { XA, XB });" + use, true},
		{ifPedantic, decls + "enum xie { XA, XB } xf2(void);" + use, true},
		{ifPedantic, decls + "enum xie { XA, XB } xf2(void) { return *xep; }" + use, true},
		{ifPedantic, decls + "_Static_assert(sizeof(enum xie { XA, XB }) == 4, \"\");" + use, true},
		{ifPedantic, decls + "__typeof__(enum xie { XA, XB }) xv;" + use, true},
		{ifPedantic, decls + "struct xs { struct { enum xie { XA, XB } xm; } xi; int xa[sizeof(enum xie)]; };" + use, true},
		{ifPedantic, decls + "enum { XZ = sizeof(enum xie { XA, XB }) };" + use, true},
		{ifPedantic, decls + "typedef enum xie { XA, XB } XT; XT xeo; int xh(void) { return xeo + *xep; }", true},
		{ifPedantic, decls + "enum xie { XA, XB } xv2; enum xie xeo = XB; int xh(void) { return xeo; }", true},
		{ifPedantic, decls + "enum xie { XA, XB } __attribute__((packed));" + use + " int xs[sizeof(enum xie) == 1 ? 1 : -1];", true},
		{ifPedantic, "void xf(void) { enum xie *xq; enum xie { XA }; (void)*xq; }", true},
		{ifPedantic, block + "(void)sizeof(enum xie { XA }); (void)*xq; (void)xeo; }", true},
		{ifPedantic, block + "(void)(*xq + sizeof(enum xie { XA })); }", true},
		{ifPedantic, block + "return (void)(sizeof(enum xie { XA }) + *xq); }", true},
		{ifPedantic, block + "xl: (void)sizeof(enum xie { XA }); (void)*xq; goto xl; }", true},
		{ifPedantic, block + "int xa[sizeof(enum xie { XA })]; (void)*xq; (void)xa; }", true},
		{ifPedantic, block + "struct xs { enum xie { XA } xm; } xv; (void)*xq; (void)xv; (void)xeo; }", true},
		{ifPedantic, block + "typedef enum xie { XA } XT; XT xv = *xq; (void)xv; }", true},
		{ifPedantic, block + "static enum xie { XA } xv; (void)*xq; (void)xv; }", true},
		{always, decls + "void xf(void) { (void)*xep; }" + def, true},
		{always, decls + "void xf(void) { xep++; }" + def, true},
		{always, decls + "void xf(void) { (void)(xep - xep2); }" + def, true},
		{always, decls + "void xf(void) { (void)xep[0]; }" + def, true},
		{always, decls + "void xf(void) { (void)xeo; }" + def, true},
		{always, decls + "int xf(void) { return sizeof xeo; }" + def, true},
		{always, decls + "int xf(void) { return sizeof *xep; }" + def, true},
		{always, decls + "int xf(void) { return sizeof(enum xie); }" + def, true},
		{always, decls + "void xf(void) { (void)xfe(); }" + def, true},
		{always, decls + "void xf(void) { (void)(enum xie)1; }" + def, true},
		{always, decls + "void xf(void) { (void)*xep; enum xie { XA }; }", true},
		{always, decls + "void xk(enum xie { XA, XB } xv);" + use, true},
		{always, decls + "void xk(int xa[sizeof(enum xie { XA, XB })]);" + use, true},
		{always, decls + "int xk(xa) enum xie { XA, XB } xa; { return *xep; }", true},
		{always, decls + "int xh(void) { return *xep + (int)sizeof(enum xie { XA, XB }); }", true},
		{always, "void xf(void) { enum xie *xq; (void)*xq; enum xie { XA }; }", true},
		{always, block + "(void)*xq; __extension__ enum xie { XA }; (void)*xq; }", true},
		{always, block + "if (sizeof(enum xie { XA })) (void)*xq; }", true},
		{always, block + "if (1) (void)sizeof(enum xie { XA }); (void)*xq; }", true},
		{always, block + "switch (0) case 0: (void)sizeof(enum xie { XA }); (void)*xq; }", true},
		{always, block + "switch (0) { case 0: ; enum xie { XA } xv; (void)*xq; (void)xv; } }", true},
		{always, block + "do (void)0; while (sizeof(enum xie { XA }) == 0); (void)*xq; }", true},
		{always, block + "while (sizeof(enum xie { XA }) == 0) (void)*xq; }", true},
		{always, block + "for (; sizeof(enum xie { XA }) == 0;) ; (void)*xq; }", true},
		{always, block + "(void)({ enum xie { XA } xv = XA; xv; }); (void)*xq; }", true},
		{always, block + "{ (void)sizeof(enum xie { XA }); } (void)*xq; }", true},
	})
}

// TestForwardEnumPositionRun: the definition may stand wherever a type is
// written, and the program then runs with the complete type.
func TestForwardEnumPositionRun(t *testing.T) {
	checkGccProgram(t, "testdata/enum_forward_position.want", "testdata/enum_forward_position.c")
}

// TestIncompleteParameter: a function whose prototype has a parameter of an
// enum type that is not defined (GNU C) cannot be called: gcc "type of formal
// parameter 1 is incomplete". The prototype alone is fine, and so is a call
// after the definition of the enum.
func TestIncompleteParameter(t *testing.T) {
	const decls = "enum xie; void xg(enum xie); "
	checkSeverities(t, []sevTest{
		{ifPedantic, decls + "void (*xp)(enum xie) = xg; enum xie { XA }; void xh(void) { xg(XA); xp(XA); }", true},
		{always, decls + "void xf(void) { xg(0); }", true},
		{always, "void xg(enum xie); void xf(void) { xg(0); }", true},
		{always, decls + "void xf(void) { xg(0); } enum xie { XA }; void xh(void) { xg(XA); }", true},
		{always, decls + "void xf(void) { (void)sizeof(xg(0)); }", true},
		{always, "enum xie; void xk(int, enum xie, const enum xie); void xf(void) { xk(0, 0, 0); }", true},
		{always, "enum xie; void xf(void (*xp)(enum xie)) { xp(0); }", true},
		{always, "enum xie; void xf(void (*xp)(enum xie)) { (*xp)(0); }", true},
		{always, "enum xie; void xf(void (**xpp)(enum xie)) { (*xpp)(0); }", true},
		{always, "enum xie; void xf(void (**xpp)(enum xie)) { xpp[0](0); }", true},
		{always, "enum xie; struct xs { void (*xm)(enum xie); } xv; void xf(void) { xv.xm(0); }", true},
		{always, "enum xie; void (*xr(void))(enum xie); void xf(void) { xr()(0); }", true},
	})
}

// TestIncompleteEnumDefinition: a function definition cannot have a parameter
// or a result of an enum type that is not defined: gcc "parameter 1 ('xa')
// has incomplete type", "return type is an incomplete type". The definition
// of the enum in the body comes too late; one later in the parameter list
// does not.
func TestIncompleteEnumDefinition(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ifPedantic, "enum xie; void xg(enum xie); enum xie *xk(enum xie *xa, enum xie (*xb)(enum xie)) { (void)xb; return xa; }", true},
		{ifPedantic, "enum xie; void xg(enum xie xa); enum xie { XA }; void xg(enum xie xa) { (void)xa; } void xh(void) { xg(XA); }", true},
		{ifPedantic, "enum xie; void xg(void) { void xk(enum xie xa); }", true},
		{always, "enum xie; void xg(enum xie xa) { }", true},
		{always, "void xg(enum xie xa) { }", true},
		{always, "enum xie; void xg(enum xie) { }", true},
		{always, "enum xie; void xg(int xb, const enum xie xa) { }", true},
		{always, "enum xie; void xg(enum xie xa) { enum xie { XA }; }", true},
		{always, "enum xie; void xg(xa) enum xie xa; { }", true},
		{always, "enum xie; enum xie xg(void) { }", true},
		{always, "enum xie; const enum xie xg(void) { }", true},
	})
	// A parameter without a name is told by its position, as in gcc
	// ("parameter 2 has incomplete type").
	for src, want := range map[string]string{
		"enum xie; void xg(int xb, enum xie) { }":    "parameter 2 has incomplete type: undefined enum 'xie'",
		"struct xs; void xg(struct xs, int xb) { }":  "parameter 1 has incomplete type",
		"enum xie; void xg(int xb, enum xie xa) { }": "parameter 'xa' has incomplete type",
	} {
		if msg := compileError(t, src); !strings.Contains(msg, want) {
			t.Errorf("%s\n\tgot  %s\n\twant %s", src, msg, want)
		}
	}
}

// TestEnumParameterRun: parameters of an enum type that is defined after the
// prototype, or later in the same parameter list.
func TestEnumParameterRun(t *testing.T) {
	checkGccProgram(t, "testdata/enum_param.want", "testdata/enum_param.c")
}

// TestTentativeEnum: a tentative definition at file scope may have the type
// of an enum that is defined further on (GNU C), as with a struct; gcc asks
// for the size at the end of the file, "storage size of 'xv' isn't known".
// An initializer, an array and a block need the type at once.
func TestTentativeEnum(t *testing.T) {
	const def = " enum xie { XA, XB = 1L << 40 };"
	checkSeverities(t, []sevTest{
		{ifPedantic, "enum xie xv;" + def + " int xh(void) { return sizeof xv; }", true},
		{ifPedantic, "enum xie xv;" + def + " int xa[sizeof xv == 8 ? 1 : -1]; enum xie xv = XB;", true},
		{ifPedantic, "enum xie xv, *xp = &xv; enum xie xv;" + def + " enum xie xv; int xh(void) { return *xp + xv; }", true},
		{ifPedantic, "volatile enum xie xv; static const enum xie xc;" + def + " int xh(void) { return xc + xv; }", true},
		{ifPedantic, "typedef enum xie XT; XT xv;" + def + " int xh(void) { return xv; }", true},
		{ifPedantic, "enum xie xv; void xf(void) { enum xie *xq = &xv; (void)xq; }" + def, true},
		{always, "enum xie xv;", true},
		{always, "static enum xie xv;", true},
		{always, "enum xie xv; void xf(void) { enum xie { XA }; }", true},
		{always, "enum xie xv; int xh(void) { return xv; }" + def, true},
		{always, "enum xie xv; int xa[sizeof xv];" + def, true},
		{always, "enum xie xv = 0;" + def, true},
		{always, "enum xie xv[2];" + def, true},
		{always, "void xf(void) { enum xie xv; enum xie { XA }; }", true},
		{always, "void xf(void) { static enum xie xv; enum xie { XA }; }", true},
	})
}

// TestTentativeEnumRun: the objects have the size, the alignment and the
// values of the complete type.
func TestTentativeEnumRun(t *testing.T) {
	checkGccProgram(t, "testdata/enum_tentative.want", "testdata/enum_tentative.c")
}

// TestEnumScope: the definition of an enum in a scope that has not declared
// its tag is a new type (C11 6.7.2.3p4-5): one that an enclosing scope refers
// to stays incomplete, gcc "invalid use of undefined type 'enum xie'", and a
// pointer to the one is none to the other, gcc "initialization of 'enum xe *'
// from incompatible pointer type 'enum xe *'". A reference in the block uses
// the type of the enclosing scope, and the parameters of a function are in the
// scope of its body.
func TestEnumScope(t *testing.T) {
	const fwd = "enum xie *xep; "
	const def = "enum xe { XC } *xp; "
	checkSeverities(t, []sevTest{
		{ifPedantic, fwd + "void xf(void) { enum xie *xq = xep; (void)xq; } enum xie { XA }; int xg(void) { return *xep; }", true},
		{ifPedantic, "void xf(enum xie *xq) { enum xie { XA, XB }; *xq = XA; }", true},
		{ifPedantic, "void xf(void) { enum xie *xq; enum xie { XA }; (void)*xq; }", true},
		{ok, def + "void xf(void) { enum xe *xq = xp; { enum xe *xr = xp; (void)xr; } (void)xq; }", true},
		{ok, def + "enum xe xv; int xf(void) { enum xe { XA, XB } xw = xv; return xw; }", true},
		{always, fwd + "void xf(void) { enum xie { XA, XB }; *xep = XA; }", true},
		{always, fwd + "void xf(void) { enum xie { XA, XB }; } int xg(void) { return *xep; }", true},
		{always, fwd + "void xf(void) { enum xie; enum xie { XA }; (void)*xep; }", true},
		{always, "void xf(void) { enum xie *xq; { enum xie { XA }; (void)*xq; } }", true},
		{always, "enum xe { XC }; void xf(void) { enum xe { XA = 1 }; enum xe { XB }; }", true},
		{unlessLoose, fwd + "void xf(void) { enum xie { XA, XB }; enum xie *xq = xep; }", true},
		{unlessLoose, fwd + "void xf(void) { enum xie { XA, XB } *xq = xep; } enum xie { XC }; int xg(void) { return *xep; }", true},
		{unlessLoose, fwd + "void xf(void) { enum xie *xq = xep; enum xie { XA, XB } *xr = xq; }", true},
		{unlessLoose, def + "void xf(void) { enum xe { XA, XB } *xq = xp; }", true},
		{unlessLoose, def + "void xf(enum xe { XA, XB } *xq) { xq = xp; }", true},
		{unlessLoose, "void xf(void) { enum xe { XC } *xp; { enum xe { XA, XB } *xq = xp; { enum xe *xr = xq; } } }", true},
		{unlessLoose, "void xf(void) { enum xe { XC } *xp; { enum xe { XA, XB } *xq; { enum xe *xs = xp; } } }", true},
		{unlessLoose, "void xf(void) { enum xe { XA = 1 } *xp; { enum xe *xq = xp; enum xe { XB } *xr = xq; } }", true},
		{unlessLoose, def + "void xf(void) { struct xs { enum xe { XA, XB } xm; } xv; enum xe *xq = xp; }", true},
		{unlessLoose, def + "void xf(void) { xp = (enum xe { XA, XB } *)0; enum xe *xq = xp; }", true},
	})
}

// TestEnumScopeRun: the types of one tag in nested scopes each have their own
// size and constants, and the one outside is what it was after the block.
func TestEnumScopeRun(t *testing.T) {
	checkGccProgram(t, "testdata/enum_scope.want", "testdata/enum_scope.c")
}

// TestIncompleteObject: an object whose type is incomplete has no value
// (C11 6.3.2.1p2), gcc: "'xobj' has an incomplete type 'struct xinc'". Its
// address and its type may be asked for, and an array of unknown size is used
// as a pointer.
func TestIncompleteObject(t *testing.T) {
	const decls = "extern struct xinc xobj, *xop; extern union xuinc xuo; extern int xia[]; "
	const enum = "extern enum xie xeo; "
	checkSeverities(t, []sevTest{
		{ok, decls + "void xf(void) { &xobj; &*xop; (void)&xuo; xia; (void)xia; (void)sizeof &xobj; xop = &xobj; &(xobj); }", true},
		{ok, decls + "__typeof__(xobj) *xq; __typeof__((xobj)) *xr; int xf(void) { return _Generic(xobj, default: 1) + _Generic(*xop, default: 1) + __builtin_types_compatible_p(__typeof__(xobj), int); }", true},
		{ok, decls + "struct xinc { int x; }; union xuinc { int y; }; void xf(void) { xobj; (void)xuo; xobj, 1; }", true},
		{always, decls + "void xf(void) { xobj; }", true},
		{always, decls + "void xf(void) { xobj; } struct xinc { int x; };", true},
		{always, decls + "void xf(void) { (void)xobj; }", true},
		{always, decls + "void xf(void) { xuo; }", true},
		{always, decls + "void xf(void) { (void)xuo; }", true},
		{always, decls + "void xf(void) { xobj, 1; }", true},
		{always, decls + "void xf(void) { 1, xobj; }", true},
		{always, decls + "void xf(void) { (1, xobj); }", true},
		{always, decls + "void xf(void) { 1 ? xobj : xobj; }", true},
		{always, decls + "void xf(void) { for (xobj;;) ; }", true},
		{always, decls + "void xf(void) { if (1) xuo; }", true},
		{always, decls + "void xf(void) { __extension__ xobj; }", true},
		{always, decls + "void xf(void) { (xobj); }", true},
		{always, decls + "void xf(void) { ({ xobj; }); }", true},
		{always, decls + "void xf(void) { __builtin_constant_p(xobj); }", true},
		{always, decls + "void xf(void) { *&xobj; }", true},
		{always, "void xf(void) { extern struct xinc2 xlo; xlo; }", true},
		{always, enum + "void xf(void) { xeo; }", true},
		{always, enum + "void xf(void) { (void)xeo; }", true},
		{always, enum + "void xf(void) { xeo, 1; }", true},
		{always, enum + "void xf(void) { 1 ? xeo : xeo; }", true},
		{always, enum + "void xf(void) { int x = xeo; }", true},
		{always, enum + "void xf(void) { while (xeo) ; }", true},
		{always, enum + "void xf(void) { switch (xeo) { } }", true},
		{always, "extern const enum xie xceo; int xf(void) { return xceo; }", true},
	})
}

// TestAlignofIncompleteRun: _Alignof of a declared object of incomplete type
// is what gcc has (testdata/alignof_incomplete.c); of the type, or of an
// object that is only pointed to, it is an error. (The rows have __alignof__
// because "_Alignof (expression)" is not ISO C.)
func TestAlignofIncompleteRun(t *testing.T) {
	const decls = "extern struct xinc xobj, *xop; extern union xuinc xuo; "
	checkSeverities(t, []sevTest{
		{ok, decls + "int xn = __alignof__(xobj) + __alignof__(xuo) + __alignof__((xobj));", true},
		{ifPedantic, "extern enum xie xeo; int xn = __alignof__(xeo);", true},
		{always, decls + "int xn = __alignof__(*xop);", true},
		{always, decls + "int xn = _Alignof(struct xinc);", true},
		{always, decls + "int xn = __alignof__(union xuinc);", true},
		{always, decls + "int xn = sizeof xobj;", true},
		{always, decls + "int xn = sizeof(xuo);", true},
	})
	checkGccProgram(t, "testdata/alignof_incomplete.want", "testdata/alignof_incomplete.c")
}

// TestExternTypeofStatementExpr: the typeof of a block-scope "extern" may have
// a statement expression, whose declarations are its own; the declared type
// has to agree with the object's other declarations as ever.
func TestExternTypeofStatementExpr(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ifPedantic, "void xf(int xn) { extern __typeof__(({ int xz = xn; xz; })) xx, *xy; extern __typeof__(({ long xz = xn; &xz; })) xw; xx = *xy + *xw; }", true},
		{ifPedantic, "void xf(int xn) { extern __typeof__(({ xn; })) xx; xx = 1; } int xx = 2;", true},
		{ifPedantic, "void xf(int xn) { extern __typeof__(({ int xz = xn; xz; })) xx; int xz = 1; xx = xz; }", true},
		{ifPedantic, "void xf(int xn) { extern __typeof__(({ static long xs; xs; })) xx; extern long xx; }", true},
		{ifPedantic, "int xf(int xn) { extern __typeof__(({ (char)xn; })) xx; return sizeof xx; }", true},
		{always, "void xf(int xn) { extern __typeof__(({ xundeclared; })) xx; }", true},
		{always, "void xf(int xn) { extern __typeof__(({ char xc = 0; xc; })) xx; extern long xx; }", true},
		{always, "int xf(int xn) { extern __typeof__(({ enum { XA = 5 }; xn; })) xx; return XA; }", true},
		{always, "void xf(int xn) { extern __typeof__(({ extern int xin; xin; })) xx; } int xk(void) { return xin; }", true},
		{always, "void xf(int xn) { extern __typeof__(({ int xz = xn; xz; })) xx; (void)xz; }", true},
	})
	checkGccProgram(t, "testdata/extern_typeof_stmtexpr.want", "testdata/extern_typeof_stmtexpr.c")
}

// TestStaticVLATypeof: an object with static storage duration has no variable
// length array type (C11 6.7.6.2p2), also when typeof gives it the type: gcc
// "storage size of 'xx' isn't constant". A pointer to such an array and an
// element of it are fine.
func TestStaticVLATypeof(t *testing.T) {
	const decls = "void xf(int xn) { int xv[xn]; int xw[2][xn]; int xu[xn][2]; "
	checkSeverities(t, []sevTest{
		{ok, decls + "__typeof__(xv) xx; static __typeof__(&xv) xq; static __typeof__(xv) *xp = 0; static __typeof__(*xv) xe; static __typeof__(xv[0]) xy; (void)xx; (void)xq; (void)xp; (void)xe; (void)xy; }", true},
		{always, decls + "static __typeof__(xv) xx; }", true},
		{always, decls + "static __typeof__(xv) xx = {0}; }", true},
		{always, decls + "static __typeof__(xw) xx; }", true},
		{always, decls + "static __typeof__(xw[0]) xx; }", true},
		{always, decls + "static __typeof__(xu) xx; }", true},
		{always, decls + "typedef __typeof__(xv) XT; static XT xx; }", true},
		{always, decls + "static _Thread_local __typeof__(xv) xx; }", true},
		{always, decls + "static int xx[xn]; }", true},
	})
}

// TestTypedefOrdinaryName: a typedef name is an ordinary identifier, so a
// scope that declares it has no object, function or enumerator of that name
// and the other way round (C11 6.7p3): gcc "'XT' redeclared as different kind
// of symbol". Another scope may declare the name as it likes, and tags,
// members and labels have name spaces of their own.
func TestTypedefOrdinaryName(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "typedef int XT; void xf(void) { XT XT = 1; (void)XT; } void xg(XT XT) { (void)XT; } struct xs { XT XT; };", true},
		{ok, "typedef struct XT XT; struct XT { int xa; }; XT xv; int XU; struct XU { int xa; };", true},
		{ok, "int XT; int xf(void) { typedef int XT; XT xv = 1; return xv; } typedef int XU; void xg(void) { int XU; { typedef long XU; XU xx = 1; (void)xx; } XU = 1; }", true},
		{ok, "typedef int XT, XU; void xf(void) { for (int XT = 0; XT < 1; XT++) ; { extern int XT; XT = 1; } { int XU(void); XU(); } }", true},
		{ok, "typedef int XT; typedef int XT; void xf(void) { typedef XT XT; XT xv = 1; (void)xv; }", true},
		{always, "int XT; typedef int XT;", true},
		{always, "typedef int XT; int XT;", true},
		{always, "extern int XT; typedef int XT;", true},
		{always, "int XT(void); typedef int XT;", true},
		{always, "typedef int XT; int XT(void);", true},
		{always, "void XT(void) { } typedef int XT;", true},
		{always, "enum { XT }; typedef int XT;", true},
		{always, "void xf(void) { int XT; typedef int XT; }", true},
		{always, "void xf(void) { typedef int XT; int XT; }", true},
		{always, "void xf(void) { static int XT; typedef int XT; }", true},
		{always, "void xf(void) { extern int XT; typedef int XT; }", true},
		{always, "void xf(void) { typedef int XT; extern int XT; }", true},
		{always, "void xf(void) { int XT(void); typedef int XT; }", true},
		{always, "void xf(void) { typedef int XT; int XT(void); }", true},
		{always, "void xf(void) { enum { XT }; typedef int XT; }", true},
		{always, "void xf(int XT) { typedef int XT; }", true},
	})
}

// TestTypedefRedefinition: a typedef name is declared again in its scope only
// for the same type, and not for a variably modified one (C11 6.7p3). gcc:
// "conflicting types for 'XT'", "redefinition of typedef 'XT' with different
// type" where the two are compatible and not the same (an array with and
// without its bound, a function with and without a prototype, an enum and
// its integer type), "redefinition of typedef 'XT' with variably modified
// type".
func TestTypedefRedefinition(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "typedef int XA; typedef XA XB; typedef int XB; typedef XB XA; typedef int XM[3]; typedef int XM[1 + 2]; typedef const char *XP; typedef char const *XP;", true},
		{ok, "typedef int (*XF)(int xa, char *xb); typedef int (*XF)(int, char *); typedef int (*XF)(const int, char *const); typedef void XG(int xa[3]); typedef void XG(int *);", true},
		{ok, "typedef unsigned long XS; typedef unsigned long int XS; typedef long unsigned XS; typedef struct xs { int xa; } XT; typedef struct xs XT; typedef XT XT;", true},
		{ok, "typedef int XN[]; typedef int XN[]; typedef int XK(); typedef int XK(); typedef int XV(void); typedef int XV(void);", true},
		{ok, "typedef enum { XA1 } XE; typedef XE XE; typedef int XT __attribute__((aligned(8))); typedef int XT; typedef int XU; typedef int XU __attribute__((aligned(8)));", true},
		{ok, "typedef int XT; void xf(void) { typedef long XT; typedef long XT; { typedef char XT; typedef XT XU; typedef char XU; } typedef long XT; XT xv = 1; (void)xv; }", true},
		{ifPedantic, "typedef enum xe XE; typedef enum xe XE; enum xe { XA1 }; typedef enum xe XE;", true},
		{always, "typedef long XT; typedef long long XT;", true},
		{always, "typedef char XT; typedef signed char XT;", true},
		{always, "typedef int *XT; typedef int *restrict XT;", true},
		{always, "typedef int XF(int, ...); typedef int XF(int);", true},
		{always, "typedef int XT[]; typedef int XT[3];", true},
		{always, "typedef int (*XT)[]; typedef int (*XT)[3];", true},
		{always, "typedef int XF(); typedef int XF(int);", true},
		{always, "typedef int XF(void); typedef int XF();", true},
		{always, "enum xe { XA1 }; typedef enum xe XT; typedef unsigned XT;", true},
		{always, "void xf(void) { typedef int XT; typedef long XT; }", true},
		{always, "void xf(void) { typedef int XT; typedef const int XT; }", true},
		{always, "void xf(void) { typedef int *XT; typedef int *XT; typedef long *XT; }", true},
		{always, "void xf(void) { typedef struct { int xa; } XT; typedef struct { int xa; } XT; }", true},
		{always, "void xf(void) { typedef int XT[]; typedef int XT[3]; }", true},
		{always, "void xf(int xn) { typedef int XT[xn]; typedef int XT[xn]; }", true},
	})
}

// TestTypedefNameReuse: a label may have the name of a typedef (labels are in
// a name space of their own, C11 6.2.3), and so may an enumeration constant of
// an inner scope, which hides the typedef from the end of its enumerator on
// (C11 6.2.1p7). gcc accepts these; in one scope it has "'XT' redeclared as
// different kind of symbol".
func TestTypedefNameReuse(t *testing.T) {
	const td = "typedef int XT; "
	checkSeverities(t, []sevTest{
		{ok, td + "void xf(void) { goto XT; XT: ; } void xg(void) { XT: ; goto XT; } void xh(void) { XT : ; }", true},
		{ok, td + "int xf(int xc) { XT xv = 1; if (xc) XT: return xv; else XU: xv = 2; switch (xc) { case 1: XV: return sizeof(XT); default: XW: ; } return 0; }", true},
		{ok, td + "void xf(void) { for (;;) XT: break; do XU: ; while (0); while (0) XV: ; XW: __attribute__((unused)); XT xv; XX: (void)xv; }", true},
		{ok, td + "int xf(int xc) { XT: return _Generic(xc, XT: 1, default: 2) + (xc ? sizeof(XT) : 2) + (xc ? (XT)1 : 2) + (xc && (XT)1) + (xc && sizeof(XT)); }", true},
		{ok, td + "struct xs { XT : 3; XT xa : 2; const XT : 1; }; void xf(void) { struct { XT : 3; XT xb : 2; } xv; XT: (void)xv; }", true},
		{ok, td + "int xf(void) { { enum { XT = 3 }; if (XT != 3) return 1; } XT xv = 1; return xv; } XT xw;", true},
		{ok, td + "int xf(void) { enum xe { XA1, XT } xv = XT; { XT: ; } return xv + XT; } int xg(void) { enum { XA2 = sizeof(XT), XT }; return XT; }", true},
		{ok, td + "int xf(void) { enum { XT = sizeof(XT), XU = sizeof(XT) }; enum { XV = XT }; return XT + XU + XV; }", true},
		{ok, td + "int xf(void) { return sizeof(enum { XT = 2 }) + XT; } int xg(void) { return (enum { XA1, XT })1 + XT; } void xh(void) { enum { XT } xv; (void)xv; }", true},
		{ok, td + "int xf(void) { enum xe { XT }; { typedef char XT; XT xv = 0; return sizeof xv; } }", true},
		{ok, td + "int xf(void) { struct xs { enum { XT } xe; int xa; }; return XT; } void xg(void) { int XT; { enum { XT }; } }", true},
		{ok, td + "enum { XA1 = sizeof(XT), XB1 = (XT)2 }; void xf(void) { struct XT { int xa; }; union xu { int XT; } xv; goto XT; XT: (void)xv; }", true},
		{ifPedantic, td + "void xf(void) { void *xp = &&XT; goto *xp; XT: ; } void xg(void) { goto *&&XT; XT: ; }", true},
		{ifPedantic, td + "void xf(void) { __label__ XA1, XT; goto XT; XT: ; XA1: ; } void xg(void) { __label__ XT; XT xv = 1; (void)xv; goto XT; XT: ; }", true},
		{ifPedantic, td + "int xf(void) { return ({ XT: ; 1; }) + ({ enum { XT = 5 }; XT; }); }", true},
		{always, td + "enum { XT = 3 };", true},
		{always, td + "enum xe { XA1, XT };", true},
		{always, td + "struct xs { enum { XT } xe; int xa; };", true},
		{always, "void xf(void) { typedef int XT; enum { XT }; }", true},
		{always, "void xf(void) { enum { XT }; typedef int XT; }", true},
		{always, td + "void xf(void) { enum { XT }; int XT; }", true},
		{always, td + "void xf(void) { enum { XT = 1, XT }; }", true},
		{always, td + "void xf(void) { enum { XT }; XT xv; }", true},
		{always, td + "int xf(void) { struct xs { enum { XT } xe; XT xa; }; return 0; }", true},
		{always, td + "int xf(void) { for (enum { XT = 2 } xi = XT; ; ) return xi; }", true},
		{always, td + "void xf(void) { XT: XT: ; }", true},
		{always, td + "void xf(void) { goto XT; }", true},
		{always, td + "void xf(void) { case XT: ; }", true},
		{always, td + "int xf(int xa) { return xa && XT; }", true},
		{always, td + "void xf(enum { XT } xa, XT xb);", true},
	})
	checkGccProgram(t, "testdata/typedef_name_reuse.want", "testdata/typedef_name_reuse.c")
}

// TestArrayFromLiteral: GNU C initializes an array from a compound literal of
// its type where the array has static storage ("initializer element is not
// constant" with -pedantic). For an automatic array gcc has "array
// initialized from non-constant array expression", and for a literal of
// another array type "invalid initializer".
func TestArrayFromLiteral(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ifPedantic, "int xa[2] = (int[2]){1, 2};", true},
		{ifPedantic, "int xa[] = (int[]){1, 2}; int xn = sizeof xa;", true},
		{ifPedantic, "int xa[2] = (const int[2]){1, 2};", true},
		{ifPedantic, "const int xa[2] = (int[2]){1, 2}; int xb[2] = (int[]){1, 2}; int xc[2] = ((int[2]){3, 4});", true},
		{ifPedantic, "int xa[2][2] = (int[2][2]){{1, 2}, {3, 4}}; int xb[2][2] = {(int[2]){1, 2}, {3, 4}};", true},
		{ifPedantic, "char xs[] = (char[]){\"abc\"}; char xt[4] = (char[]){\"abc\"};", true},
		{ifPedantic, "enum xe { XA1 }; enum xe xa[2] = (unsigned[2]){1, 2}; unsigned xb[2] = (enum xe[2]){XA1};", true},
		{ifPedantic, "struct xs { int xa[2]; int xb; }; struct xs xv = {(int[2]){1, 2}, 3}; struct xs xw = {.xa = (int[2]){1, 2}};", true},
		{ifPedantic, "typedef int XA[2]; XA xa = (XA){1, 2}; XA xb[2] = {(XA){1, 2}, (XA){3}};", true},
		{ifPedantic, "void xf(void) { static int xb[] = (int[]){1, 2, 3}; static char xs[] = (char[]){\"ab\"}; }", true},
		{ifPedantic, "void xf(void) { static struct { int xa[2]; } xv = {(int[2]){1, 2}}; }", true},
		{ifPedantic, "struct xs { int xa; } xr = (struct xs){1};", true},
		{ok, "int xx; int *xa[2] = {(int[2]){1, 2}, &xx}; int (*xp)[2] = &(int[2][2]){{1, 2}}[0];", true},
		{ok, "void xf(void) { int *xp = (int[2]){1, 2}; int (*xq)[2] = &(int[2]){1, 2}; struct { int *xp; } xv = {(int[2]){1, 2}}; }", true},
		{ok, "void xf(void) { struct xs { int xa; } xv = (struct xs){1}, xw[2] = {(struct xs){1}, (struct xs){2}}; }", true},
		{always, "void xf(void) { int xb[2] = (int[2]){1, 2}; }", true},
		{always, "void xf(void) { int xb[] = (int[]){1, 2}; }", true},
		{always, "void xf(void) { int xb[2] = ((int[2]){1, 2}); }", true},
		{always, "void xf(void) { int xb[2] = (const int[2]){1, 2}; }", true},
		{always, "void xf(int xn) { int xb[2] = (int[2]){xn, 2}; }", true},
		{always, "void xf(void) { char xs[] = (char[]){\"abc\"}; }", true},
		{always, "void xf(void) { char xs[4] = (char[4]){\"abc\"}; }", true},
		{always, "void xf(void) { struct xs { int xa[2]; } xv = {(int[2]){1, 2}}; }", true},
		{always, "void xf(void) { struct xs { int xa[2]; } xv = {.xa = (int[2]){1, 2}}; }", true},
		{always, "void xf(void) { int xb[2][2] = {(int[2]){1, 2}, {3, 4}}; }", true},
		{always, "void xf(void) { int xb[2][2] = {[1] = (int[2]){1, 2}}; }", true},
		{always, "void xf(void) { (void)(int[2][2]){(int[2]){1, 2}}; }", true},
		{always, "void xf(int xn) { (void)(struct { int xa[2]; }){(int[2]){xn, 2}}; }", true},
		{always, "int xa[3] = (int[2]){1, 2};", true},
		{always, "int xa[2] = (int[3]){1, 2, 3};", true},
		{always, "int xa[3] = (int[]){1, 2};", true},
		{always, "long xb[2] = (int[2]){1, 2};", true},
		{always, "unsigned xa[2] = (int[2]){1, 2};", true},
		{always, "char xs[5] = (char[4]){\"abc\"};", true},
		{always, "signed char xs[4] = (char[4]){\"abc\"};", true},
		{always, "const int *xb[2] = (int *[2]){0, 0};", true},
		{always, "struct xs { int xa; }; struct xt { int xa; }; struct xt xw[2] = (struct xs[2]){{1}};", true},
		{always, "void xf(void) { long xb[2] = (int[2]){1, 2}; }", true},
		{always, "struct xs { int xa[2]; int xb; }; struct xs xv = {(int[3]){1, 2, 3}, 3};", true},
		{always, "int xa[2] = {(int[2]){1, 2}};", true},
	})
	checkGccProgram(t, "testdata/array_from_literal.want", "testdata/array_from_literal.c")
}

// TestLiteralAddressInFunction: a compound literal in a function is an
// automatic object (C11 6.5.2.5p5), so its address is no constant for the
// initializer of a static one: gcc "initializer element is not constant".
func TestLiteralAddressInFunction(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "int *xp = (int[2]){1, 2}; int *xq = &(int){1}; struct xs { int xa; } *xr = &(struct xs){1}; const char *xc = (const char[]){\"abc\"};", true},
		{ok, "int **xr = &(int *){&(int){1}}; int *xa[] = {&(int){1}}; int *xz = &((struct { int xa; }){1}).xa; int *xw = &((int[]){1, 2})[1];", true},
		{ok, "void xf(void) { static int xx = sizeof(&(int){1}); static int *xp = 0 ? &(int){1} : 0; static int xn = sizeof((int[3]){1}); }", true},
		{ok, "void xf(void) { int *xr = &(int){1}; int *xq = (int[2]){1, 2}; (void)xr; (void)xq; }", true},
		{ifPedantic, "void xf(void) { static struct xs { int xa; } xr = (struct xs){1}; static int xi = (int){1}; }", true},
		{always, "void xf(void) { static int *xr = &(int){1}; }", true},
		{always, "void xf(void) { static int *xr = (int[2]){1, 2}; }", true},
		{always, "void xf(void) { static struct xs { int xa; } *xr = &(struct xs){1}; }", true},
		{always, "void xf(void) { static const char *xr = (const char[]){\"abc\"}; }", true},
		{always, "void xf(void) { static int *xr[] = {&(int){1}}; }", true},
		{always, "void xf(void) { static struct { int *xp; } xs = {&(int){2}}; }", true},
		{always, "void xf(void) { static int **xr = &(int *){&(int){1}}; }", true},
		{always, "void xf(void) { static int *xr = (int *)&(int){1} + 1; }", true},
		{always, "void xf(void) { static long xl = (long)&(int){1}; }", true},
		{always, "void xf(void) { static _Bool xb = &(int){1}; }", true},
		{always, "void xf(void) { static int xc = &(int){1} != 0; }", true},
		{always, "void xf(void) { static int *xr = ((int[]){1, 2}) + 1; }", true},
		{always, "void xf(void) { static int *xq = &((int[]){1, 2})[1]; }", true},
		{always, "void xf(void) { static int *xz = &((struct { int xa; }){1}).xa; }", true},
		{always, "void xf(void) { { static int *xr = &(int){1}; } }", true},
	})
}

// TestLiteralFunctionType: a compound literal has an object type (C11
// 6.5.2.5p1): gcc "compound literal has function type". With the type from
// typeof a cast is refused in the same place, gcc "cast specifies function
// type".
func TestLiteralFunctionType(t *testing.T) {
	const decls = "typedef int XF(void); int xg(void); "
	checkSeverities(t, []sevTest{
		{ok, decls + "void xf(void) { (void)(XF *){0}; (void)(int (*)(void)){xg}; (void)(__typeof__(xg) *){xg}; (void)(__typeof__(&xg)){xg}; }", true},
		{ok, decls + "void xf(void) { __typeof__(xg) *xp = (__typeof__(xg) *)0; (void)xp; (void)(__typeof__(*&xg) *)0; (void)(__typeof__(&xg))0; }", true},
		{always, decls + "int xh(void) { return ((int(void)){0})(); }", true},
		{always, decls + "XF *xp = &(XF){0};", true},
		{always, decls + "int xx = sizeof((XF){0});", true},
		{always, decls + "void xf(void) { (void)(XF){xg}; }", true},
		{always, decls + "void xf(void) { (void)(XF){0,}; }", true},
		{always, decls + "void xf(void) { (void)(void (void)){xf}; }", true},
		{always, decls + "void xf(void) { (void)(__typeof__(xg)){0}; }", true},
		{always, decls + "void xf(void) { (void)(__typeof__(*xg)){0}; }", true},
		{always, decls + "int xx = sizeof((__typeof__(xg)){0});", true},
		{always, decls + "void xf(void) { (void)(__typeof__(xg))0; }", true},
		{always, decls + "void xf(void) { (void)(XF)0; }", true},
	})
}

// TestTypeofFunctionArray: "typeof(f) *a[2]" for a function f is an array of
// pointers to the type of f; "typeof(f) a[2]" is an array of functions, gcc
// "declaration of 'a' as array of functions".
func TestTypeofFunctionArray(t *testing.T) {
	const decls = "int xg(void); "
	checkSeverities(t, []sevTest{
		{ok, decls + "__typeof__(xg) *xa[2] = {xg, 0}; __typeof__(xg) *xb[2][3]; __typeof__(xg) **xc[2] = {0}; __typeof__(xg) *(*xpa)[2] = &xa;", true},
		{ok, decls + "__typeof__(*xg) *xa[2] = {xg, 0}; __typeof__(&xg) xb[2] = {xg, 0}; int (*xc[2])(void); __typeof__(&xa) xpa = &xc;", true},
		{ok, decls + "void xf(void) { __typeof__(xg) *xa[2] = {xg, 0}; (void)xa; (void)(__typeof__(xg) *[2]){xg, 0}; (void)sizeof(__typeof__(xg) *[2]); }", true},
		{ok, decls + "void xf(__typeof__(xg) *xa[2]); void xf(int (*xa[2])(void)) { (void)xa; } struct xs { __typeof__(xg) *xa[2]; } xv = {{xg, 0}};", true},
		{ok, decls + "extern __typeof__(xg) *xa[]; __typeof__(xg) *xa[] = {xg}; int xn = sizeof xa; typedef __typeof__(xg) *XT[2]; XT xt = {xg, xg};", true},
		{unlessLoose, decls + "__typeof__(xg) *xa[2] = {xg, 0}; long (*xb[2])(void); __typeof__(&xa) xpa = &xb;", true},
		{always, decls + "__typeof__(xg) xa[2];", true},
		{always, decls + "void xf(void) { __typeof__(xg) xa[2]; }", true},
		{always, decls + "void xf(void) { (void)(__typeof__(xg)[2]){0}; }", true},
		{always, decls + "void xf(void) { (void)sizeof(__typeof__(xg)[2]); }", true},
		{always, decls + "void xf(__typeof__(xg) xa[2]);", true},
		{always, decls + "struct xs { __typeof__(xg) xa[2]; };", true},
	})
	checkGccProgram(t, "testdata/typeof_func_array.want", "testdata/typeof_func_array.c")
}

// TestConstObjectInit: GNU C reads the value of a const object in the
// initializer of a static one (constobject.go): the object is const, not
// volatile, and has a constant initializer; a member or an element is read if
// the initializer names it. gcc has "initializer element is not constant"
// for everything else, and no constant in the other places that need one.
func TestConstObjectInit(t *testing.T) {
	const sv = "struct xs { int xa; int xb[2]; struct { int xc; } xin; unsigned xu : 3; }; const struct xs xv = {1, {2, 3}, {4}, 5}; "
	checkSeverities(t, []sevTest{
		{ok, "const int xy = 1; int xx = xy; static const int xs = 2; int xz = xs + xy; void xf(void) { static const int xk = 3; static int xl = xk + xy; }", true},
		{ok, "const char xa = 0x42; const double xb = (double)xa; const double xc = xa; double xd = 1 + (double)xa; double xj[] = {(double)xa, xa, 1 + xa};", true},
		{ok, "const int xa = 1.5; const _Bool xb = 5; const unsigned char xc = 44; const float xf = 1.5; typedef const int XC; XC xd = 2; int xx[] = {xa, xb, xc, xd, xf > 1, -xf};", true},
		{ok, "const int xa = 3; const int xb = xa * xa; const int xc = xb - xa; int xx = xc ? xb : xa; int xy = xa && xb; int xz = !xa + ~xb + (xa << 2) + (xa > xb);", true},
		{ok, "int xo[4]; int *const xcp = &xo[1]; int *xq = xcp; int *xr = xcp + 2; const char *const xs = \"abc\"; const char *xt = xs; int xn = xs == xs; int xm = xs != 0;", true},
		{ok, "int xg(void); int (*const xfp)(void) = xg; int (*xfq)(void) = xfp; const int xy = 1; int xx = *&xy; int *xp = (int *)xy;", true},
		{ok, sv + "int xx[] = {xv.xa, xv.xb[1], xv.xin.xc, xv.xu, (&xv)->xa, (*&xv).xb[0]};", true},
		{ok, "const int xa[4] = {1, 2, [3] = 4}; const int xg[2][2] = {{1, 2}, {3, 4}}; const char xs[] = \"abc\"; const int xi = 1; int xx[] = {xa[0], 1[xa], xa[3], xg[1][0], xs[1], xa[xi], xa[1] + xa[0]};", true},
		{ifPedantic, "const int xa[6] = {[1 ... 4] = 7}; int xx = xa[2];", true},
		{ifPedantic, "struct xs { int xa; int xf[]; }; const struct xs xv = {1, {2, 3}}; int xy = xv.xf[1];", true},
		{ifPedantic, sv + "struct xs xr[3] = {[0 ... 2] = xv};", true},
		{ok, sv + "struct xs xw = xv; struct xs xu[2] = {xv, [1] = xv}; const struct xs xc = xv; int xx = xc.xb[1];", true},
		{ok, "struct xs { int xa; }; struct xt { struct xs xin; int xb; }; const struct xt xv = {{1}, 2}; struct xs xw = xv.xin; struct xt xu = {xv.xin, xv.xb}; const struct xs xe[2] = {{1}, {2}}; struct xs xf = xe[1];", true},
		{ok, "union xu { int xa; float xf; }; const union xu xv = {1}; int xx = xv.xa; const union xu xw = {.xf = 1}; float xg = xw.xf;", true},
		{ok, "const struct { volatile int xa; int xb; } xv = {1, 2}; int xx = xv.xa + xv.xb;", true},
		{ok, "extern const int xy; const int xy = 1; int xx = xy; const int xz = 2; extern const int xz; int xw = xz; _Thread_local const int xt = 1; int xu = xt;", true},
		{ok, "void xf(void) { const int xk = 1; static int xz = xk; const int *xp = &xk; { static int xw[] = {xk, xk + 1}; } (void)xp; }", true},
		{ok, "void xf(void) { const struct { int xa; } xk = {1}; const int xa[2] = {1, 2}; register const int xr = 1; static int xz = xk.xa, xw = xa[1], xv = xr; }", true},
		{always, "const int xy; int xx = xy;", true},
		{always, "extern const int xy; int xx = xy;", true},
		{always, "const volatile int xy = 1; int xx = xy;", true},
		{always, "int xy = 1; int xx = xy;", true},
		{always, "static const int xy; int xx = xy; static const int xy = 1;", true},
		{always, "const int xy = 1; const int *const xp = &xy; int xx = *xp;", true},
		{always, "const int xa[2] = {1, 2}; const int *const xp = xa; int xx = xp[1];", true},
		{always, "const int xa[2] = {1, 2}; int xx = *xa;", true},
		{always, "const int xa[2] = {1, 2}; int xx = *(xa + 1);", true},
		{always, "const int xy = 1; int xx = *(int *)&xy;", true},
		{always, sv + "const struct xs *const xp = &xv; int xx = xp->xa;", true},
		{always, "const struct { int xa; int xb; } xv = {1}; int xx = xv.xb;", true},
		{always, "const int xa[4] = {1}; int xx = xa[3];", true},
		{always, "const int xa[2] = {1, 2}; int xx = xa[2];", true},
		{always, "const int xa[2] = {1, 2}; int xx = xa[-1];", true},
		{always, "const char xs[4] = \"ab\"; char xc = xs[3];", true},
		{always, "const struct xs { int xa; } xv; int xx = xv.xa;", true},
		{always, "struct xs { const int xa; int xb; }; struct xs xv = {1, 2}; int xx = xv.xa;", true},
		{always, "union xu { int xa; float xf; }; const union xu xv = {1}; float xg = xv.xf;", true},
		{always, "union xu { int xa; float xf; }; const union xu xv = {.xf = 1}; int xx = xv.xa;", true},
		{always, "const int xy = 1; int xx = (xy, 2);", true},
		{always, "const int xy = 0; int xx = 1 / xy;", true},
		{always, "void xf(int xn) { const int xk = xn; static int xz = xk; }", true},
		{always, "void xf(void) { const int xk = 1; int xj = xk; static int xz = xj; }", true},
		{always, "void xf(const int xk) { static int xz = xk; }", true},
		{always, "void xf(void) { const int xk = 1; static const int *xp = &xk; }", true},
		{always, "const int xy = 2; int xa[xy];", true},
		{always, "const int xy = 2; enum { XA1 = xy };", true},
		{always, "const int xy = 2; struct xs { int xa : xy; };", true},
		{always, "const int xy = 2; _Static_assert(xy == 2, \"\");", true},
		{always, "const int xy = 2; void xf(int xc) { switch (xc) { case xy: ; } }", true},
	})
	checkGccProgram(t, "testdata/const_object_init.want", "testdata/const_object_init.c")
}

// TestStringLiteralInit: in the initializer of a static object gcc takes two
// string literals of the same characters for one object (their addresses
// subtract and compare), takes the addresses at one offset in two others for
// different, and reads a character of a literal, "abc"[1]. A character is no
// constant in the other places that need one.
func TestStringLiteralInit(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "int xz = (&\"Foobar\"[1] - &\"Foobar\"[0]); long xa = \"abc\" - \"abc\"; long xb = (\"abc\" + 2) - \"abc\"; long xc = &\"abc\"[3] - \"abc\";", true},
		{ok, "long xa = (char *)L\"ab\" - (char *)L\"ab\"; long xb = L\"ab\" + 1 - L\"ab\"; long xc = (long)\"abc\" - (long)\"abc\"; long xd = \"ab\" \"c\" + 1 - \"abc\";", true},
		{ok, "int xa = \"abc\" == \"abc\"; int xb = \"abc\" != \"abd\"; int xc = \"abc\" == \"abd\"; int xd = \"abc\" < \"abc\" + 1; int xe = &\"Foobar\"[1] > &\"Foobar\"[0];", true},
		{ok, "int xa = \"abc\" == \"abcd\"; int xb = \"abc\" == \"\"; int xc = \"abc\" + 1 == \"abd\" + 1; int xd = \"abc\" == \"ab\\0\"; int xe = \"abc\" + 3 == \"xyz\" + 3;", true},
		{ok, "int xo; int xa = \"abc\" == (char *)&xo; int xb = (void *)\"abc\" != (void *)&xo; long xc = (long)\"abc\" == (long)\"abd\";", true},
		{ok, "char xa = \"abc\"[1]; char xb = \"abc\"[3]; char xc = 1[\"abc\"]; char xd = (\"abc\")[1]; char xe = (*&\"abc\")[1]; char xg = \"abc\"[1] + \"xy\"[0];", true},
		{ok, "const char *const xs = \"abc\"; long xz = xs - \"abc\"; void xf(void) { static long xl = \"abc\" + 1 - \"abc\"; static char xc = \"abc\"[1]; }", true},
		{always, "int xz = (&\"Foobar\"[1] - &\"Fooba\"[0]);", true},
		{always, "long xz = \"abc\" - \"abc\\0\";", true},
		{always, "int xi = \"abc\" - \"abd\";", true},
		{always, "int xi = \"abc\" > \"abd\";", true},
		{always, "int xi = \"abc\" == \"abc\\0\";", true},
		{always, "int xi = \"abc\" + 1 == \"bc\";", true},
		{always, "int xi = \"abc\" + 1 == \"abd\";", true},
		{always, "int xi = \"abc\" + 4 == \"xyz\";", true},
		{always, "int xo; int xj = (char *)&xo == \"abc\" + 1;", true},
		{always, "int xi = \"abc\" == (char[]){\"abc\"};", true},
		{always, "char xe = \"abc\"[4];", true},
		{always, "char xe = \"abc\"[-1];", true},
		{always, "int xe = L\"abc\"[1];", true},
		{always, "char xe = *\"abc\";", true},
		{always, "char xe = *(\"abc\" + 1);", true},
		{always, "char xe = (&\"abc\"[1])[1];", true},
		{always, "const char *const xs = \"abc\"; char xe = xs[1];", true},
		{always, "int xa[\"abc\"[1]];", true},
		{always, "enum { XA1 = \"abc\"[1] };", true},
		{always, "void xf(int xc) { switch (xc) { case \"abc\"[1]: ; } }", true},
		{always, "_Static_assert(\"abc\"[1] == 98, \"\");", true},
		{always, "struct xs { int xa : \"abc\"[1] - 90; };", true},
	})
	checkGccProgram(t, "testdata/string_literal_init.want", "testdata/string_literal_init.c")
}

// TestSizeofVLAOperand: sizeof evaluates an operand of variable length array
// type (C11 6.5.3.4p2), so that a cast or a call in it happens and the size
// is that of the type the operand has then; testdata/sizeof_vla_operand.c
// prints what gcc's program prints.
func TestSizeofVLAOperand(t *testing.T) {
	checkGccProgram(t, "testdata/sizeof_vla_operand.want", "testdata/sizeof_vla_operand.c")
}

// TestVLAUnknownBound: "int (*p)[][n]" points to an array of unknown bound of
// variable length arrays, an incomplete type: it has no size, no object is
// declared with it, and its elements have the size that n gives.
func TestVLAUnknownBound(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "void xf(int xn) { int (*xp)[][xn]; (void)xp; }", true},
		{ok, "void xf(int xn) { int (*xp)[][xn] = 0; (void)sizeof(**xp); (void)sizeof((*xp)[0]); (void)sizeof((*xp)[0][0]); }", true},
		{ok, "void xf(int xn) { int (*xp)[][xn] = 0; (void)&(*xp)[1]; (void)*xp; (void)(*xp + 1); }", true},
		{ok, "void xf(int xn) { typedef int XT[][xn]; XT *xp = 0; (void)xp; }", true},
		{ok, "void xf(int xn, int xa[][xn]) { (void)xa[1][0]; }", true},
		{ok, "void xf(int xn, int (*xa)[][xn]) { (void)(*xa)[1][0]; }", true},
		{ok, "void xf(int xn, int xa[][xn][2]) { (void)xa; }", true},
		{ok, "void xf(int xn) { int (*xp)[][xn][2]; int (*xq)[][2][xn]; (void)xp; (void)xq; }", true},
		{ok, "void xf(int xn) { int (*xp)[][xn] = 0; int (*xq)[][xn] = xp; int (*xr)[3][xn] = xp; int (*xs)[][3] = xp; (void)xq; (void)xr; (void)xs; }", true},
		{ok, "void xf(int xn) { int xa[2][xn]; int (*xp)[][xn] = &xa; (void)xp; }", true},
		{ok, "void xf(int xn) { int (*xp)[][xn] = 0; (void)(int (*)[][xn])xp; (void)(int (*)[xn])xp; }", true},
		{ok, "void xf(int xn) { int (*xp)[][xn] = 0; int xx = (*xp)[1][2]; (*xp)[0][0] = xx; }", true},
		{ok, "void xf(int xn) { int (*xp)[][xn] = 0; __typeof__(*xp) *xq = xp; __typeof__((*xp)[0]) *xr = *xp; (void)xq; (void)xr; }", true},
		{ok, "void xf(int xn) { static int (*xp)[][xn]; }", true},
		{ok, "void xf(int xn) { int (*xp)[][xn] = 0; for (int xi = 0; xi < 2; xi++) (*xp)[xi][0] = xi; }", true},
		{ok, "void xf(int xn) { char (*xp)[][xn] = 0; (void)((*xp)[1] - (*xp)[0]); (void)(&(*xp)[1] - &(*xp)[0]); }", true},
		{ok, "int xg(int xn, int xa[][xn]); int xh(int xn) { int xb[2][xn]; return xg(xn, xb) + xg(xn, (int (*)[xn])xb); }", true},
		{always, "void xf(int xn) { int xa[][xn]; }", true},
		{always, "void xf(int xn) { int xa[][xn] = {{1}}; }", true},
		{always, "void xf(int xn) { extern int xa[][xn]; }", true},
		{always, "void xf(int xn) { static int xa[][xn]; }", true},
		{always, "void xf(int xn) { int (*xp)[][xn] = 0; (void)sizeof(*xp); }", true},
		{always, "void xf(int xn) { int (*xp)[][xn] = 0; xp++; }", true},
		{always, "void xf(int xn) { int (*xp)[][xn] = 0; (void)(xp + 1); }", true},
		{always, "void xf(int xn) { int (*xp)[][xn] = 0; (void)(xp - xp); }", true},
		{always, "void xf(int xn) { int (*xp)[][xn] = 0; (void)xp[1]; }", true},
		{always, "void xf(int xn) { typedef int XT[][xn]; XT xa; }", true},
		{always, "void xf(int xn) { typedef int XT[][xn]; (void)sizeof(XT); }", true},
		{always, "void xf(int xn) { (void)sizeof(int[][xn]); }", true},
		{always, "void xf(int xn) { (void)sizeof(int (*)[][xn]); (void)_Alignof(int[][xn]); }", true},
		{always, "void xf(int xn) { int (*xp)[][][xn]; (void)xp; }", true},
		{always, "void xf(int xn) { int (*xp)[xn][]; (void)xp; }", true},
		{always, "int xn; int (*xp)[][xn];", true},
		{always, "void xf(int xn) { int (*xp)[][xn] = &(int[2][xn]){}; }", true},
		{always, "void xf(int xn) { extern int (*xp)[][xn]; }", true},
	})
	checkGccProgram(t, "testdata/vla_unknown_bound.want", "testdata/vla_unknown_bound.c")
}

// TestVLAPointerLiteral: a compound literal may have the type of a pointer to
// a variable length array; with a variable length array type itself gcc has
// "compound literal has variable size".
func TestVLAPointerLiteral(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "void xf(void) { unsigned xn = 10; typedef double XT[xn]; (void)(double (*)[xn])((unsigned char (*)[sizeof (XT)]){ 0 }); }", true},
		{ok, "void xf(int xn) { (void)(int (*)[xn]){0}; }", true},
		{ok, "void xf(int xn) { int xa[2][xn]; int (*xp)[xn] = (int (*)[xn]){xa}; (void)xp; }", true},
		{ok, "void xf(int xn) { int xa[2][xn]; int (**xpp)[xn] = &(int (*)[xn]){xa}; (void)xpp; }", true},
		{ok, "void xf(int xn) { int xa[2][xn]; (int (*)[xn]){xa} = xa; }", true},
		{ok, "void xf(int xn) { int xa[2][xn]; (void)sizeof((int (*)[xn]){xa}); (void)sizeof(*(int (*)[xn]){xa}); }", true},
		{ok, "void xf(int xn) { int xa[2][xn]; (void)((int (*)[xn]){xa})[1][0]; (void)((int (*)[xn]){xa} + 1); }", true},
		{ok, "void xf(int xn) { int xa[2][xn]; (void)(int (*[2])[xn]){xa, xa}; }", true},
		{ok, "void xf(int xn) { int xa[2][xn]; int (*(*xq)[2])[xn] = &(int (*[2])[xn]){xa, xa}; (void)xq; }", true},
		{ok, "void xf(int xn) { (void)(int (*)[][xn]){0}; }", true},
		{ok, "void xf(int xn) { typedef int XT[xn]; (void)(XT *){0}; (void)(XT **){0}; }", true},
		{ok, "void xf(int xn) { (void)(char (*)[xn++]){0}; }", true},
		{ok, "void xf(int xn) { for (int xi = 0; xi < 2; xi++) (void)(char (*)[xn + xi]){0}; }", true},
		{ok, "int xg(int xn, char (*xp)[xn]); int xh(int xn, char *xb) { return xg(xn, (char (*)[xn]){(void *)xb}); }", true},
		{always, "void xf(int xn) { (void)(int[xn]){0}; }", true},
		{always, "void xf(int xn) { (void)(int[xn]){}; }", true},
		{always, "void xf(int xn) { (void)(int[2][xn]){0}; }", true},
		{always, "void xf(int xn) { (void)(int[xn][2]){0}; }", true},
		{always, "int xn; int (*xp)[xn] = (int (*)[xn]){0};", true},
		{always, "void xf(int xn) { typedef int XT[xn]; (void)(XT){0}; }", true},
	})
	checkGccProgram(t, "testdata/vla_pointer_literal.want", "testdata/vla_pointer_literal.c")
}

// TestAlignofNamed: "*&x" is x for _Alignof, as in gcc, so it has an
// alignment while the type of x is incomplete; what is only pointed to has
// none, and neither has "*&x" a size or a value.
func TestAlignofNamed(t *testing.T) {
	const decls = "extern struct xinc xobj, *xop; extern int xia[], (*xpa)[]; "
	checkSeverities(t, []sevTest{
		{ok, decls + "int xn = __alignof__(*&xobj) + __alignof__(*&*&xobj) + __alignof__(*(&xobj)) + __alignof__((*&(xobj)));", true},
		{ok, decls + "int xn = __alignof__(*&xia) + __alignof__(*xia) + __alignof__(*&xia[0]) + __alignof__(*&*xia);", true},
		{ok, decls + "int xf(void) { return _Generic(*&xobj, default: 1); } __typeof__(*&xobj) *xq;", true},
		{ifPedantic, "extern enum xie xeo; int xn = __alignof__(*&xeo);", true},
		{always, decls + "int xn = __alignof__(*&*xop);", true},
		{always, decls + "int xn = __alignof__(*(&xobj + 0));", true},
		{always, decls + "int xn = __alignof__(*xpa);", true},
		{always, decls + "int xn = __alignof__(*&*xpa);", true},
		{always, decls + "int xn = sizeof(*&xobj);", true},
		{always, decls + "void xf(void) { (void)*&xobj; }", true},
		{always, "void xf(void) { register int xr; (void)__alignof__(*&xr); }", true},
		{always, "struct xs { int xb : 3; } xv; int xn = __alignof__(*&xv.xb);", true},
	})
	checkGccProgram(t, "testdata/alignof_named.want", "testdata/alignof_named.c")
}

// TestExternTypeofLocal: a block-scope "extern" declaration may take its type
// with typeof from what the function declares; the declaration is of the
// file-scope object, with which its type has to agree.
//
// A difference from gcc that stays, and so is no row: for a variable length
// array xv, gcc 13 accepts "extern __typeof__(&xv) xnew;" (and "*xnew",
// "xnew[2]" with that typeof), while it refuses the same type written as
// "extern __typeof__(xv) *xnew;" or "extern int (*xnew)[xn];" ("object with
// variably modified type must have no linkage", C11 6.7.6.2p2). gaston
// refuses them all.
func TestExternTypeofLocal(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "int xloc; extern __typeof__(xloc) i; extern __typeof__(&xloc) ip; extern __typeof__(xloc + 1L) l; { char xloc; extern __typeof__(xloc) *cp; }", false},
		{ok, "void xf(int xpar) { extern __typeof__(xpar) i; static long xs; extern __typeof__(xs) l; typedef __typeof__(xpar) XT; extern XT xnew; xnew = i; }", true},
		{ok, "void xf(void) { int xloc; extern __typeof__(xloc) xnew; } int xnew = 1;", true},
		{always, "int xloc; extern __typeof__(xloc) l;", false},
		{always, "void xf(void) { int xloc; extern __typeof__(xloc) xnew; } long xnew;", true},
		{always, "extern __typeof__(xnosuch) xnew;", false},
		{always, "int xloc; extern __typeof__(xloc) xnew = 1;", false},
		{always, "int xloc; extern const __typeof__(xloc) xnew; xnew = 1;", false},
		{always, "int xv[i]; extern __typeof__(xv) xnew;", false},
		{always, "int xv[i]; extern __typeof__(xv) *xnew;", false},
	})
}

// TestExternTypeofLocalRun: testdata/extern_typeof_local.c prints what gcc's
// program prints.
func TestExternTypeofLocalRun(t *testing.T) {
	checkGccProgram(t, "testdata/extern_typeof_local.want", "testdata/extern_typeof_local.c")
}

// TestMisplacedAttribute: an attribute begins a declaration or a statement or
// follows a specifier or a declarator. After an initializer or inside an
// expression gcc has a syntax error ("expected ';' before '__attribute__'").
func TestMisplacedAttribute(t *testing.T) {
	const u = "__attribute__((unused))"
	checkSeverities(t, []sevTest{
		{ok, "int xk " + u + " = 0, xj " + u + "; static int xs " + u + " = 1; for (int xm " + u + " = 0; xm < 1; xm++) ; for (" + u + " int xm = 0; xm < 1; xm++) ;", false},
		{ok, "int *xp = (int " + u + " *)0; struct s *xq = (struct s " + u + " *)vp; I *xr = (I " + u + " *)vp; l = sizeof(struct { char c; int i; } __attribute__((packed))); l = sizeof(int " + u + ");", false},
		{ok, "void (*xp)(int xa " + u + ") = (void (*)(int xa " + u + "))fp; (void)xp;", false},
		{ifPedantic, "i = ({ int xj " + u + " = 1; xj; }) + 1;", false},
		{ok, "xl: " + u + " i++; goto xl;", false},
		{ok, "i++; " + u + " int xk; i = 1; switch (i) { case 1: i = 2; __attribute__((fallthrough)); case 2: break; }", false},
		{ok, "struct xs { int a : 3 " + u + "; int b " + u + ", c[2] " + u + "; } " + u + "; enum xe { XA " + u + " = 1, XB } " + u + "; int xg(int a " + u + ", int b) " + u + "; int xa[3] " + u + "; char xc[] " + u + " = \"abc\";", true},
		{ok, "int xg(a, b) int a " + u + "; int b; { return b; } " + u + " static int xv; " + u + " int xh(void) { return 2; }", true},
		{always, "int xk = 0 " + u + ";", false},
		{always, "int xk = 0 " + u + ";", true},
		{always, "int xk = 0, xj = 1 " + u + ";", false},
		{always, "for (int xk = 0 " + u + "; xk < 1; xk++) ;", false},
		{always, "char xc[] = \"abc\" " + u + ";", true},
		{always, "int xk = (0 " + u + ");", false},
		{always, "struct s xv = { 1 " + u + " };", true},
		{always, "i " + u + ";", false},
		{always, "i " + u + " = 1;", false},
		{always, "i = 1 " + u + ";", false},
		{always, "i++ " + u + ";", false},
		{always, "if (i " + u + ") ;", false},
		{always, "f1(i " + u + ");", false},
		{always, "1 " + u + ";", false},
		{always, "int xf(void) { return 1 " + u + "; }", true},
		{always, "void xf(void) { return " + u + "; }", true},
	})
}

// TestParameterBoundNames: the bound of an array parameter is an expression
// like any other, also in a declaration that is no definition, where nothing
// evaluates it: gcc has "'xm' undeclared here (not in a function)".
func TestParameterBoundNames(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "void xf(int xn, int xa[xn], int xb[xn * 2], int xc[sizeof xa], int xd[static xn + 1], int xe[xn][xn], int (*xg)[xn], int xh[*]);", true},
		{ok, "enum { XE = 3 }; void xf(int xa[i], int xb[XE + i], int xc[f0()], int xd[sizeof(struct { int x; }) + i], int xe[sp->a]);", true},
		{ok, "void xg(int xn, int xa[xn], int xb[i + 1]); extern void xh(int xm, int xc[xm]);", false},
		{ok, "typedef void XF(int xn, int xa[xn]); XF *xp; void xg(void (*xq)(int xn, int xa[xn + 1]));", true},
		{ok, "void xf(xn, xa) int xn; int xa[xn]; { }", true},
		{ok, "int xf(int xn, int (*xa)[xn], int (*xb)[sizeof *xa], int xc[sizeof *xa / sizeof **xa + xn]);", true},
		{always, "void xf(int xa[xnosuch]);", true},
		{always, "void xf(int xn, int xa[xm]);", true},
		{always, "void xf(int xn, int xa[xn + xnosuch]) { }", true},
		{always, "void xf(int xa[xb], int xb);", true},
		{always, "void xf(int xn, void xg(int xa[xn], int xb[xm]));", true},
		{always, "void xg(int xa[xnosuch]);", false},
		{always, "void xf(int xa[1.5 + xnosuch]);", true},
		{always, "void xg(void (*xq)(int xn, int xa[xn + xnope]));", true},
		{always, "void xf(int xn, int xa[xn == 0 ? xnosuch : 1]);", true},
		{always, "void xf(int xa[sp->xnosuch]);", true},
		{always, "void xf(xn, xa) int xn; int xa[xq]; { }", true},
	})
}

// TestBlockExternScope: an identifier that a block declares "extern" is in
// scope in that block (C11 6.2.1p4); after it gcc has "'xx' undeclared". The
// declaration takes the linkage of a declaration of the file that is visible
// (6.2.2p4); where a local hides that one, the linkage is external, and with
// a static object of the file gcc has "variable previously declared 'static'
// redeclared 'extern'".
func TestBlockExternScope(t *testing.T) {
	const decl = "void xf(void) { extern int xx, xa[3], xb[2][2]; xx = xa[1] + xb[1][1]; { xx++; } } "
	checkSeverities(t, []sevTest{
		{ok, decl + "void xg(void) { extern int xx; xx = 1; } int xx; int xh(void) { return xx; }", true},
		{ok, "int xx; " + decl + "int xh(void) { return xx + sizeof xx; } int *xp = &xx;", true},
		{ok, "static int xx; void xf(void) { extern int xx; xx = 1; { extern int xx; xx = 2; } }", true},
		{ok, "int xx; void xf(void) { int xx; { extern int xx; xx = 1; } }", true},
		{ok, decl + "void xg(void) { int xx = 1; (void)xx; }", true},
		{always, decl + "int xh(void) { return xx; }", true},
		{always, decl + "int xh(void) { return xa[1]; }", true},
		{always, decl + "int xh(void) { return xb[1][1]; }", true},
		{always, decl + "int xh(void) { return sizeof xx; }", true},
		{always, decl + "int *xh(void) { return &xx; }", true},
		{always, decl + "int *xp = &xx;", true},
		{always, decl + "__typeof__(xx) xy;", true},
		{always, "void xf(void) { { extern int xx; } xx = 1; }", true},
		{always, "void xf(void) { for (;;) { extern int xx; } xx = 1; }", true},
		{always, "void xf(int xn) { { extern int xx; xx = xn; } { xx = 2; } }", true},
		{always, "void xf(int xn) { if (xn) { extern int xx; xx = xn; } else { extern long xx; } }", true},
		{always, "static int xx; void xf(void) { int xx; { extern int xx; } }", true},
		{always, "static int xx; void xf(int xx) { { extern int xx; } }", true},
		{always, "static int xx; void xf(void) { extern int xx; { int xx; { extern int xx; } } }", true},
		{always, "void xf(void) { int xx; { extern int xx; } } static int xx;", true},
	})
}

// TestBlockExternScopeRun: testdata/block_extern_scope.c prints what gcc's
// program prints.
func TestBlockExternScopeRun(t *testing.T) {
	checkGccProgram(t, "testdata/block_extern_scope.want", "testdata/block_extern_scope.c")
}

// TestWideShiftConstant: a constant shifted by a constant count of the width
// of its type or more, up to 2^31. gcc 13 warns (-Wshift-count-overflow),
// folds it to 0, or to -1 for a negative value shifted right, and takes the
// result where it takes what it can fold: an enumerator, a bit-field width,
// the index of a designator, a case label, in _Static_assert and in a static
// initializer; -pedantic says there that it is no constant expression. It is
// no array bound with static storage and no alignment, and a negative count
// is not folded at all. gaston refused all of these as "known only at run
// time".
//
// In a static initializer gcc's -pedantic message depends on what is between
// the shift and the initializer: see shownWideShift.
func TestWideShiftConstant(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ifPedantic, "enum xe { XA = 1 << 32 };", true},
		{ifPedantic, "enum xe { XA = (1 >> 40) + 2 };", true},
		{ifPedantic, "enum xe { XA = -(1 << 32) };", true},
		{ifPedantic, "enum xe { XA = ~(-1 >> 32) };", true},
		{ifPedantic, "enum xe { XA = 1LL << 64 };", true},
		{ifPedantic, "enum xe { XA = -1LL >> 70 };", true},
		{ifPedantic, "enum xe { XA = 1u << 32 };", true},
		{ifPedantic, "enum xe { XA = (__int128)1 << 128 == 0 };", true},
		{ifPedantic, "enum xe { XA = 1 << 2147483647 };", true},
		{ifPedantic, "enum xe { XA = (int)(double)(1 << 32) };", true},
		{ifPedantic, "struct xs { int xm : (1 << 32) + 3; };", true},
		{ifPedantic, "_Static_assert((1 << 32) == 0, \"zero\");", true},
		{ifPedantic, "_Static_assert((-1 >> 32) == -1, \"sign\");", true},
		{ifPedantic, "int xg[4] = { [(1 << 32) + 1] = 9 };", true},
		{ifPedantic, "int xg = 1 << 32;", true},
		{ifPedantic, "int xg = (1 << 32) + 7;", true},
		{ifPedantic, "long xg = (long)(1 << 32);", true},
		{ifPedantic, "int xg = !(1 << 32);", true},
		{ifPedantic, "int xg = (1 << 32) ? 3 : 4;", true},
		{ifPedantic, "int xg = 1 ? (1 << 32) : 4;", true},
		{ifPedantic, "int xg = (1 << 32) || 1;", true},
		{ifPedantic, "int xg = (1 >> 32) < 5;", true},
		{ifPedantic, "double xg = 1 << 32;", true},
		{ifPedantic, "unsigned char xg = (unsigned char)(1 << 32);", true},
		{ifPedantic, "int xg[] = { 1 << 32, 2 };", true},
		{ifPedantic, "struct { int xa; unsigned xb : 3; } xg = { 1, 1 << 33 };", true},
		{ifPedantic, "switch (i) { case 1 << 32: break; }", false},
		{ifPedantic, "switch (i) { case -(1 << 32) + 1: break; }", false},
		{ifPedantic, "static int xl = 1 << 32;", false},
		{ifPedantic, "enum { XL = 1 << 32 };", false},
		{ifPedantic, "struct { int xm : (1 << 32) + 3; } xv; (void)xv;", false},
		{ok, "int xg = -(1 << 32);", true},
		{ok, "int xg = ~(1 << 32);", true},
		{ok, "int xg = +(1 << 32);", true},
		{ok, "int xg = -(1 << 32) + 1;", true},
		{ok, "void *xg = (void *)(1 << 32);", true},
		{ok, "double xg = (double)(1 << 32);", true},
		{ok, "int xg = (int)(double)(1 << 32);", true},
		{ok, "int xg = 0 ? 1 << 32 : 2;", true},
		{ok, "int xg = 1 || (1 << 32);", true},
		{ok, "int xg = 0 && (1 << 32);", true},
		{ok, "int xg = sizeof(1 << 32);", true},
		{ok, "enum xe { XA = 0 ? 1 << 32 : 2, XB = 1 || (1 << 32), XC = sizeof(1 << 32) };", true},
		{ok, "i = 1 << 32; i = 1 >> 40; i = -1 >> 40; l = 1LL << 64;", false},
		{ok, "int xl[2] = { 1 << 32, 1 }; (void)xl;", false},
		{ok, "int xl[(1 << 32) + 2]; (void)xl;", false},
		{unlessLoose, "int *xg = 1 << 32;", true},
		{always, "enum xe { XA = 1 << -1 };", true},
		{always, "enum xe { XA = 1 >> -1 };", true},
		{always, "int xg = 1 << -1;", true},
		{always, "struct xs { int xm : (1 << -1) + 3; };", true},
		{always, "_Static_assert((1 << -1) == 0, \"x\");", true},
		{always, "int xg[(1 << 32) + 2];", true},
		{always, "struct xs { int xm[(1 << 32) + 2]; };", true},
		{always, "_Alignas(((1 << 32) + 1) * 8) int xg;", true},
		{always, "int xg = sizeof(int[(1 << 32) + 2]);", true},
		{always, "static int xl[(1 << 32) + 2];", false},
		{always, "switch (i) { case 1 << -1: break; }", false},
	})
	// The values, and the same shifts where they are computed at run time.
	checkGccProgram(t, "testdata/shift_wide_const.want", "testdata/shift_wide_const.c")
	// The warning is given once, also where the parser folds.
	for _, src := range []string{
		"enum { A = 1 << 32 };",
		"struct s { int m : (1 << 32) + 3; };",
		"int g = 1 << 32;",
		"int y; void f(int x) { switch (x) { case 1 << 32: y = 1; } }",
	} {
		if _, warnings := compileWarnings(t, src); strings.Count(warnings, "left shift count >= width of type") != 1 || strings.Count(warnings, "warning:") != 1 {
			t.Errorf("%s: warnings %q, want one of the shift count", src, warnings)
		}
	}
}

// TestEnumPointerOtherSign: "enum e *" and "unsigned *" point to compatible
// types where enum e has no negative enumerator; "enum e *" and "int *" do
// not, and for gcc they are not two types that differ in signedness either:
// its diagnostic is -Wincompatible-pointer-types, not -Wpointer-sign, which
// gcc 14 made an error. gaston had the second, a warning that only
// -pedantic asked for. The same for an enumeration with a negative
// enumerator and unsigned, and for the enumerations that have the size of
// long.
func TestEnumPointerOtherSign(t *testing.T) {
	const big = "enum xb { XB = 0x100000000 } *xbp; enum xn { XN = -0x100000000 } *xnp; "
	checkSeverities(t, []sevTest{
		{unlessLoose, "ep = ip;", false},
		{unlessLoose, "ip = ep;", false},
		{unlessLoose, "np = up;", false},
		{unlessLoose, "up = np;", false},
		{unlessLoose, "enum e *x = ip; (void)x;", false},
		{unlessLoose, "int *x = ep; (void)x;", false},
		{unlessLoose, "const enum e *x = ip; (void)x;", false},
		{unlessLoose, "const int *x = ep; (void)x;", false},
		{unlessLoose, "unsigned *x = np; (void)x;", false},
		{unlessLoose, "extern void g(enum e *); g(ip);", false},
		{unlessLoose, "extern void g(int *); g(ep);", false},
		{unlessLoose, "extern void g(enum neg *); g(up);", false},
		{unlessLoose, "extern void g(unsigned *); g(np);", false},
		{unlessLoose, "enum e *xr(int *p) { return p; }", true},
		{unlessLoose, "int *xr(enum e *p) { return p; }", true},
		{unlessLoose, "struct xs { enum e *m; } xv = {&i};", true},
		{unlessLoose, "enum e xe; int *xp = &xe;", true},
		{unlessLoose, big + "void xf(void) { xbp = lp; }", true},
		{unlessLoose, big + "void xf(void) { lp = xbp; }", true},
		{unlessLoose, big + "void xf(void) { xnp = ulp; }", true},
		{unlessLoose, big + "void xf(void) { ulp = xnp; }", true},
		{unlessLoose, big + "void xf(void) { xbp = llp; }", true},
		{unlessLoose, big + "void xf(void) { xbp = ip; }", true},
		{ok, "ep = up; up = ep; np = ip; ip = np;", false},
		{ok, "enum e *x = up; unsigned *y = ep; enum neg *z = ip; int *w = np; (void)x; (void)y; (void)z; (void)w;", false},
		{ok, "extern void g(enum e *, unsigned *, enum neg *, int *); g(up, ep, ip, np);", false},
		{ok, "enum e *xr(unsigned *p) { return p; } int *xq(enum neg *p) { return p; }", true},
		{ifPedantic, big + "void xf(void) { xbp = ulp; ulp = xbp; xnp = lp; lp = xnp; }", true}, // for the enumerators
		{ok, "ep = (enum e *)ip; ip = (int *)ep; ep = 0; ip = (void *)ep;", false},
	})
	// The options act on it as on any two incompatible pointer types.
	bin := driverBin(t)
	outcome := func(cc, stmt, opts string) string {
		dir := tree(t, map[string]string{"a.c": "enum e { A } *ep; int *ip; long *lp;\nvoid f(void) { " + stmt + " }\n"})
		got := runIn(t, dir, cc, append(strings.Fields(opts), "-c", "-o", os.DevNull, "a.c")...)
		if got.status != 0 {
			return "refused " + got.stderr
		}
		return "accepted " + got.stderr
	}
	for _, opts := range []string{
		"", "-fpermissive", "-w", "-w -fpermissive", "-Werror", "-fpermissive -Werror", "-pedantic-errors", "-fpermissive -pedantic-errors",
		"-Wno-incompatible-pointer-types", "-Wno-error=incompatible-pointer-types", "-Wno-pointer-sign", "-Wall -Wextra -pedantic",
		"-Werror=incompatible-pointer-types", "-fpermissive -Werror=incompatible-pointer-types", "-fpermissive -Wno-incompatible-pointer-types",
	} {
		if got, want := outcome(bin, "ep = ip;", opts), outcome(bin, "lp = ip;", opts); got != want {
			t.Errorf("%q: enum e * from int *: %s\nlong * from int *: %s", opts, got, want)
		}
	}
	if checkGcc() {
		if got := outcome("gcc", "ep = ip;", ""); !strings.HasPrefix(got, "accepted ") || !strings.Contains(got, "[-Wincompatible-pointer-types]") {
			t.Errorf("gcc: %s", got)
		}
	}
}
