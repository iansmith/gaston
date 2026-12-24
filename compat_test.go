package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// compatDecls are the names that the programs of TestCompatibleTypes use.
const compatDecls = `
typedef unsigned wchar; typedef int I; typedef const int CI; typedef int F(int); typedef int A3[3];
enum e { E0, E1 }; enum e2 { E20 }; enum neg { NEG = -1 };
struct s { int a; }; struct t { int a; }; union u { int a; };
int i, *ip, **ipp, a3[3], a33[3][3], (*ap3)[3], f1(int), f0(void), fv(int, ...), (*fp)(int);
const int ci, *cip; volatile int *vip; const volatile int *cvip; int *const icp = 0; int *restrict rip;
unsigned u, *up; long l, *lp; long long ll, *llp; unsigned long *ulp; short *shp; char *cp; signed char *scp;
unsigned char *ucp; const char *ccp; double d, *dp; long double *ldp; float *flp; _Bool b;
void *vp, **vpp; const void *cvp; struct s *sp; struct t *tp; union u *uup; enum e e, *ep; enum e2 *e2p; enum neg *np;
int noproto(); struct undefined *undef; char **cpp; const char **ccpp; char *const *cpcp;
`

// A sevTest is a program and how severe gaston's diagnostic of it is. Its
// source is statements of a function, or declarations if file is set.
type sevTest struct {
	sev  severity
	src  string
	file bool
}

const (
	ok     = severity(-1) // accepted
	strict = severity(-2) // rejected always, where gcc rejects with -pedantic-errors only
)

// TestCompatibleTypes checks which conversions and redeclarations are accepted.
// GASTON_CHECK_GCC=1 checks that gcc agrees.
func TestCompatibleTypes(t *testing.T) {
	checkSeverities(t, []sevTest{
		// the same types
		{ok, "ip = &i; ip = a3; ip = a33[1]; ap3 = a33; ap3 = &a3; ipp = &ip; fp = f1; fp = &f1; fp = *f1;", false},
		{ok, "vp = ip; ip = vp; vp = 0; ip = 0; ip = (void *)0; fp = 0; fp = (void *)0; cvp = cip; cvp = vp;", false},
		{ok, "cip = ip; vip = ip; cvip = cip; cvip = vip; ip = icp; ip = rip; rip = ip; ip = (int *)cip; ccp = \"a\"; cp = \"a\";", false},
		{ok, "ip = 1 - 1; ip = (char)0; ip = 0L; ip = '\\0'; ip = !1; ip = E0; ip = 1 ? 0 : 0; ip = (void *)(1 - 1);", false},
		{unlessLoose, "ip = i * 0;", false},
		{unlessLoose, "ip = (i, 0);", false},
		{ok, "b = ip; l = d; e = i; i = e; d = i; int x = b; unsigned y = -1;", false},
		{ok, "long int *x = lp; unsigned long int *y = ulp; long long int *z = llp; int unsigned *w = up;", false},
		{ok, "up = ep; ep = up; ip = np;", false},
		{ok, "int (*x)() = f1; int (*y)(void) = f0; int (*z)(int, ...) = fv; int (*w)(const int) = f1; F *v = f1;", false},
		{ok, "int (*x)[] = &a3; int (*y)[3] = x; A3 *z = ap3; const int (*w)[3] = (const int (*)[3])ap3;", false},
		{ok, "ip = 1 ? ip : 0; ip = 1 ? vp : ip; cip = 1 ? cip : ip; i = 1 ? i : 2;", false},
		{ok, "struct { const char *s; int *p; } x = {\"a\", ip}; int *y[] = {ip, &i, 0}; const char *z[] = {\"a\", cp};", false},
		{ok, "cpcp = cpp; const int x = 1; const int *y = &x; I *z = &i; CI *w = &ci;", false},
		{ok, "sp = &(struct s){1}; undef = undef; int (*x[2])(int) = {f1, fp};", false},

		// pointers to other types
		{unlessLoose, "ip = lp;", false},
		{unlessLoose, "int *x = lp;", false},
		{unlessLoose, "lp = llp;", false},
		{unlessLoose, "long long *x = lp;", false},
		{unlessLoose, "dp = ldp;", false},
		{unlessLoose, "dp = flp;", false},
		{unlessLoose, "sp = tp;", false},
		{unlessLoose, "struct s *x = tp;", false},
		{unlessLoose, "uup = sp;", false},
		{unlessLoose, "ip = ipp;", false},
		{unlessLoose, "vpp = ipp;", false},
		{unlessLoose, "e2p = ep;", false},
		{unlessLoose, "ccpp = cpp;", false},
		{unlessLoose, "ap3 = &a33;", false},
		{unlessLoose, "int (*x)[4] = &a3;", false},
		{unlessLoose, "fp = f0;", false},
		{unlessLoose, "fp = fv;", false},
		{unlessLoose, "long (*x)(int) = f1;", false},
		{unlessLoose, "int (*x)(long) = f1;", false},
		{unlessLoose, "int (*x)(int, int) = f1;", false},
		{unlessLoose, "void (*x)(int) = f1;", false},
		{unlessLoose, "fp = ip;", false},
		{unlessLoose, "int *x[] = {ip, lp};", false},
		{unlessLoose, "struct { int *p; } x = {.p = lp};", false},
		{unlessLoose, "static int *x = &l;", false},
		{unlessLoose, "int *g(void) { return lp; }", true},
		{unlessLoose, "int *x = &l;", true},

		// pointers and integers
		{unlessLoose, "ip = 1;", false},
		{unlessLoose, "ip = i;", false},
		{unlessLoose, "int *x = i;", false},
		{unlessLoose, "i = ip;", false},
		{unlessLoose, "int x = ip;", false},
		{unlessLoose, "l = fp;", false},
		{unlessLoose, "int x[] = {1, ip};", false},
		{unlessLoose, "int g(void) { return ip; }", true},
		{unlessLoose, "int *g(void) { return 1; }", true},
		{always, "ip = d;", false},
		{always, "d = ip;", false},
		{always, "double x = ip;", false},
		{always, "double g(void) { return ip; }", true},

		// lost qualifiers, other signedness, void * and functions
		{ifPedantic, "ip = cip;", false},
		{ifPedantic, "int *x = cip;", false},
		{ifPedantic, "ip = vip;", false},
		{ifPedantic, "cip = cvip;", false},
		{ifPedantic, "vp = cip;", false},
		{ifPedantic, "ip = cvp;", false},
		{ifPedantic, "int *x = &ci;", false},
		{ifPedantic, "const struct s x = {1}; int *y = &x.a;", false},
		{ifPedantic, "const int x[2] = {1}; int *y = x;", false},
		{ifPedantic, "const int (*x)[3] = ap3;", false},
		{ifPedantic, "int *x = up;", false},
		{ifPedantic, "char *x = ucp;", false},
		{ifPedantic, "char *x = scp;", false},
		{unlessLoose, "int *x = ep;", false},
		{ifPedantic, "vp = fp;", false},
		{ifPedantic, "fp = vp;", false},
		{unlessLoose, "ip = &a3;", false},
		{ifPedantic, "char *g(void) { return ccp; }", true},

		// arguments: the same rules
		{ok, "extern void g(int *, const void *, _Bool, int *restrict, ...); g(ip, ip, ip, a3, lp); g(1 - 1, 0L, i, (char)0);", false},
		{ok, "extern void g(wchar *, char *, int (*)(int), int (*)(), F, A3); g(L\"a\", \"a\", fp, f1, &f1, ip);", false},
		{unlessLoose, "extern void g(int *); g(lp);", false},
		{unlessLoose, "extern void g(int *); g(1);", false},
		{unlessLoose, "extern void g(int); g(ip);", false},
		{unlessLoose, "extern void g(int, long *, ...); g(1, ip);", false},
		{unlessLoose, "extern void g(int (*)(void *)); g(f1);", false},
		{unlessLoose, "extern int (*g)(struct s *); g(tp);", false},
		{unlessLoose, "struct { void (*g)(int *); } x = {0}; x.g(lp);", false},
		{always, "extern void g(double); g(ip);", false},
		{always, "extern void g(int *); g(d);", false},
		{ifPedantic, "extern void g(char *); g(ccp);", false},
		{ifPedantic, "extern void g(int *); g(up);", false},
		{ifPedantic, "up = ip;", false},

		// declarations of one name
		{ok, "int x; extern int x; int x; int g(int); int g(int y); int g(const int y) { return y; } int g(int);", true},
		{ok, "int g(); int g(int); int g(int y) { return y; } int g(); extern int h[]; int h[4]; extern int h[];", true},
		{ok, "typedef int T; typedef int T; typedef F G; G g; int g(int); static int k(void); int k(void); extern int k(void);", true},
		{ok, "int g(int *restrict); int g(int *); int h(int[3]); int h(int *); int j(F); int j(F *); int k(int y[static 2]); int k(int *);", true},
		{ok, "static int x; extern int x; static int y; static int y = 1;", true},
		{ok, "enum e g(void); unsigned g(void);", true},
		{always, "int x; char x;", true},
		{always, "extern int x; unsigned x;", true},
		{always, "int x; int *x;", true},
		{always, "int x; const int x;", true},
		{always, "extern int x; volatile int x;", true},
		{always, "long x; long long x;", true},
		{always, "int x[3]; int x[4];", true},
		{ok, "int x[3]; int x[] = {1, 2}; _Static_assert(sizeof x == 12, \"\");", true},
		{always, "int x[2]; int x[2][1];", true},
		{always, "struct s x; struct t x;", true},
		{always, "int g(int); int g(long);", true},
		{always, "int g(int); long g(int);", true},
		{always, "int g(int); int g(int, int);", true},
		{always, "int g(int); int g(int, ...);", true},
		{always, "int g(int); int g(void);", true},
		{always, "int g(); int g(char);", true},
		{always, "int g(const char *); int g(char *);", true},
		{always, "int g(int); int g(char x) { return x; }", true},
		{always, "int g(int); char *g(int x) { return 0; }", true},
		{always, "int g(void); int g;", true},
		{always, "int g; int g(void);", true},
		{always, "int x; static int x;", true},
		{always, "static int x; int x;", true},
		{always, "int g(void); static int g(void);", true},
		{always, "typedef int T; typedef long T;", true},
		{always, "int x; void g(void) { extern char x; }", true},
		{always, "void g(void) { extern char x; } int x;", true},
		{always, "int g(int); void h(void) { int g(char); }", true},
		{always, "int x = 1; int x = 1;", true},
	})
}

// TestPointerOperands checks the operands of comparisons, of subtraction and
// of the conditional operator where they are pointers.
func TestPointerOperands(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "i = ip == ip; i = ip == 0; i = 0 != ip; i = ip != vp; i = cip == ip; i = ip < ip; i = cip <= vip;", false},
		{ok, "i = fp == f1; i = fp == 0; i = fp != (void *)0; i = ap3 == &a3; i = a3 > ip; i = up == ep; i = sp == sp;", false},
		{ok, "l = ip - cip; l = a3 - ip; l = ap3 - a33; l = sp - sp; l = cp - ccp;", false},
		{ok, "ip = i ? ip : vp; ip = i ? ip : a3; fp = i ? fp : f1; fp = i ? 0 : fp; ip = i ? (void *)0 : ip; sp = i ? sp : sp;", false},
		{ifPedantic, "i = ip == i;", false},
		{ifPedantic, "i = ip < 0;", false},
		{ifPedantic, "i = 1 >= ip;", false},
		{ifPedantic, "i = ip < vp;", false},
		{ifPedantic, "i = vp == fp;", false},
		{ifPedantic, "i = ip == ap3;", false},
		{ifPedantic, "vp = i ? vp : fp;", false},
		{ifPedantic, "i = ip == lp;", false},
		{ifPedantic, "i = sp != tp;", false},
		{ifPedantic, "i = cp < ucp;", false},
		{ifPedantic, "i = ipp == ip;", false},
		{ifPedantic, "i = up >= ip;", false},
		{ifPedantic, "i = vp <= fp;", false},
		{ifPedantic, "i = ip > (void *)0;", false},
		{ifPedantic, "i = ip == (char *)0;", false},
		{always, "l = ip - lp;", false},
		{always, "l = sp - tp;", false},
		{always, "l = ip - ap3;", false},
		{always, "l = up - ip;", false},
		{unlessLoose, "vp = i ? ip : lp;", false},
		{unlessLoose, "vp = i ? sp : tp;", false},
		{unlessLoose, "ip = i ? ip : 1;", false},
		{unlessLoose, "ip = i ? i : ip;", false},
		{always, "vp = i ? ip : d;", false},
		{always, "i ? d : ip;", false},
		{always, "i ? ip : 0.0;", false},
		{always, "i ? a3 : 1.5f;", false},
		{always, "i ? f1 : d;", false},
		{always, "i ? *ldp : cp;", false},
		{always, "if (0) i ? ip : d;", false},
		{ok, "i ? (void)ip : (void)0; i ? (void)0 : (void)d; d = i ? d : 1; d = i ? 1.5f : d;", false},
		{ifPedantic, "i ? ip : (void)0;", false},
		{ifPedantic, "i ? (void)0 : ip;", false},
		{ifPedantic, "i ? (void)0 : 1;", false},
		{ifPedantic, "i ? d : (void)0;", false},
		{ifPedantic, "i ? *sp : (void)0;", false},
		{always, "ip = i ? ip : (void)0;", false},
		{always, "ip = i ? (void)0 : ip;", false},
		{always, "i = (i ? (void)0 : 1) + 1;", false},
		{always, "*sp = i ? *sp : (void)0;", false},
	})
}

// checkSeverities checks which of the tests gaston accepts with which options.
// GASTON_CHECK_GCC=1 checks that gcc agrees.
func checkSeverities(t *testing.T, tests []sevTest) {
	t.Helper()
	defer func() { permissive, pedanticErrors = false, false }()
	for _, tt := range tests {
		src := compatDecls + tt.src + "\n"
		if !tt.file {
			src = compatDecls + "void test(void) {\n" + tt.src + "\n}\n"
		}
		rejects := func(mode string, want bool) {
			t.Helper()
			if msg := compileError(t, src); (msg != "") != want {
				t.Errorf("%s\n\t%s: error %q, want rejected: %v", tt.src, mode, msg, want)
			}
		}
		permissive, pedanticErrors = false, false
		rejects("default", tt.sev == always || tt.sev == strict || tt.sev == unlessLoose)
		permissive = true
		rejects("-fpermissive", tt.sev == always || tt.sev == strict)
		permissive, pedanticErrors = false, true
		rejects("-pedantic-errors", tt.sev != ok)
		if os.Getenv("GASTON_CHECK_GCC") != "" {
			file := filepath.Join(t.TempDir(), "a.c")
			if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			// gcc 13 only warns of what gcc 14 and gaston reject by default.
			for mode, want := range map[string]bool{"-w": tt.sev == always, "-pedantic-errors": tt.sev != ok} {
				if out, err := exec.Command("gcc", mode, "-fsyntax-only", file).CombinedOutput(); (err != nil) != want {
					t.Errorf("%s\n\tgcc %s: %s, want rejected: %v", tt.src, mode, out, want)
				}
			}
		}
	}
}

// TestPointerComparisonOptions: a comparison of pointers to distinct types, or
// of a pointer and an integer, is a warning that has no name in gcc 13: -w
// removes it, also with -pedantic-errors, and -Werror makes it an error. The
// letters of want are what each of the options gives: s for silence, p for a
// warning, e for an error. They are gcc 13's, except for the conditional
// operator, which gcc 14 rejects (-Wincompatible-pointer-types,
// -Wint-conversion) where gcc 13 warns.
func TestPointerComparisonOptions(t *testing.T) {
	bin := driverBin(t)
	options := []string{
		"", "-w", "-Werror", "-pedantic", "-pedantic-errors", "-fpermissive", "-Wextra", "-Wall",
		"-w -pedantic-errors", "-Wextra -Werror", "-Wno-error -pedantic-errors",
	}
	const decls = "int a[4], *p, **pp, i; unsigned *up; char *c; int (*pa)[4]; struct s *sp; struct t *tp;\n" +
		"void *vp; int (*fp)(void); long (*gp)(void); const int *cp; enum e { E } *ep;\n"
	const (
		warned   = "psepepppsee"
		gcc14    = "eeeeepeeeee"
		extra    = "ssspespssee"
		pedantic = "ssspessssse"
		silent   = "sssssssssss"
	)
	for _, tt := range []struct{ expr, want string }{
		{"p == up", warned}, {"p != up", warned}, {"p < up", warned}, {"p <= up", warned}, {"p > up", warned}, {"p >= up", warned},
		{"pp == p", warned}, {"c == p", warned}, {"pa == a", warned}, {"sp == tp", warned}, {"sp < tp", warned},
		{"fp == gp", warned}, {"fp < gp", warned}, {"vp < p", warned}, {"vp < fp", warned}, {"p <= (void *)0", warned},
		{"p == ep", warned}, {"p == (char *)0", warned},
		{"p == i", warned}, {"p < i", warned}, {"i >= p", warned}, {"p == 1", warned}, {"p < 1", warned},
		{"p < 0", extra}, {"0 > p", extra}, {"fp < 0", extra}, {"vp < 0", extra},
		{"vp == fp", pedantic}, {"fp == (void *)1", pedantic},
		{"p == cp", silent}, {"p < cp", silent}, {"up == ep", silent}, {"p == vp", silent}, {"p == 0L", silent},
		{"p == (void *)0", silent}, {"fp == (void *)0", silent}, {"p == E", silent},
		{"(i ? p : up) != 0", gcc14}, {"(i ? sp : tp) != 0", gcc14}, {"(i ? fp : gp) != 0", gcc14}, {"(i ? p : i) != 0", gcc14},
	} {
		dir := tree(t, map[string]string{"a.c": decls + "int f(void) { return " + tt.expr + "; }\n"})
		outcome := func(cc, opts string) (byte, string) {
			got := runIn(t, dir, cc, append(strings.Fields(opts), "-c", "-o", os.DevNull, "a.c")...)
			switch {
			case got.status != 0:
				return 'e', got.stderr
			case strings.Contains(got.stderr, "warning:"):
				return 'p', got.stderr
			}
			return 's', got.stderr
		}
		for i, opts := range options {
			c, said := outcome(bin, opts)
			if c != tt.want[i] {
				t.Errorf("%s with %q: %c, want %c\n%s", tt.expr, opts, c, tt.want[i], said)
			}
			// gcc 13 has no -fpermissive for C, and warns of that.
			if checkGcc() && tt.want != gcc14 && opts != "-fpermissive" {
				if g, gccSaid := outcome("gcc", opts); g != tt.want[i] {
					t.Errorf("%s with %q: gcc %c, want %c\n%s", tt.expr, opts, g, tt.want[i], gccSaid)
				}
			}
		}
	}
}
