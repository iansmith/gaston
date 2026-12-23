package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const constStoreDecls = `
typedef const int CI;
typedef int A3[3];
typedef int AI __attribute__((aligned(16)));
typedef const int ACI __attribute__((aligned(16)));
typedef struct { int a, arr[3]; const int c; int *p; } HasConst;
struct S { int a, arr[3], m[2][2]; struct { int x; } in; int bits : 3; const int cb : 3; int *p; const int *pc; const char s[4]; };
struct Outer { int n; HasConst h[2]; };
union U { int i; const char c; };
struct Plain { int a; const int *pc; };
extern const int ext;
const int arr[3] = {1, 2, 3}, two[2][2];
const struct S cs;
struct S s, *ps;
const struct S *pcs;
struct Plain pl, pl2;
int cond, var;
void fn(void);
`

// TestConstStore: a store into a const object is an error. want is part of
// gcc's message, "" for valid code. With GASTON_CHECK_GCC set, the test also
// compares each case with gcc -pedantic-errors.
func TestConstStore(t *testing.T) {
	checkGCC := os.Getenv("GASTON_CHECK_GCC") != ""
	for _, tt := range []struct{ body, want string }{
		// variables and parameters
		{"const int x = 1; x = 2;", "assignment of read-only variable 'x'"},
		{"int const x = 1; x = 2;", "assignment of read-only variable 'x'"},
		{"CI x = 1; x = 2;", "assignment of read-only variable 'x'"},
		{"static const int x = 1; x = 2;", "assignment of read-only variable 'x'"},
		{"const volatile int x = 1; x = 2;", "assignment of read-only variable 'x'"},
		{"const double x = 1; x = 2;", "assignment of read-only variable 'x'"},
		{"int x = 0; { const int x = 1; x = 2; }", "assignment of read-only variable 'x'"},
		{"ext = 1;", "assignment of read-only variable 'ext'"},
		{"cs = s;", "assignment of read-only variable 'cs'"},
		{"for (const int i = 0; i < 3; i++) ;", "increment of read-only variable 'i'"},
		{"(cp) = 1;", "assignment of read-only parameter 'cp'"},
		{"qp = 0;", "assignment of read-only parameter 'qp'"},
		{"qp[0] = 0;", ""},
		{"ca[0] = 0;", "assignment of read-only location"},
		{"ca = 0;", ""},
		// operators
		{"const int x = 1; x += 2;", "assignment of read-only variable 'x'"},
		{"const int x = 1; x <<= 2;", "assignment of read-only variable 'x'"},
		{"const int x = 1; x++;", "increment of read-only variable 'x'"},
		{"const int x = 1; ++x;", "increment of read-only variable 'x'"},
		{"const int x = 1; x--;", "decrement of read-only variable 'x'"},
		{"const int x = 1; --x;", "decrement of read-only variable 'x'"},
		{"arr[1]++;", "increment of read-only location"},
		{"--*cip;", "decrement of read-only location"},
		{"pcs->a += 1;", "assignment of member 'a' in read-only object"},
		// arrays
		{"arr[0] = 1;", "assignment of read-only location"},
		{"*arr = 1;", "assignment of read-only location"},
		{"0[arr] = 1;", "assignment of read-only location"},
		{"two[1][1] = 1;", "assignment of read-only location"},
		{"const A3 x = {1}; x[0] = 1;", "assignment of read-only location"},
		{"CI x[2] = {1}; x[0] = 1;", "assignment of read-only location"},
		{"static const char x[] = \"ab\"; x[0] = 1;", "assignment of read-only location"},
		{"const char *const x[] = {\"ab\"}; x[0] = 0;", "assignment of read-only location"},
		{"const char *x[] = {\"ab\"}; x[0] = 0;", ""},
		{"const char *x[] = {\"ab\"}; x[0][0] = 0;", "assignment of read-only location"},
		{"__func__[0] = 1;", "assignment of read-only location"},
		{"\"ab\"[0] = 1;", ""},
		// pointers
		{"*cip = 1;", "assignment of read-only location"},
		{"cip[1] = 1;", "assignment of read-only location"},
		{"*(cip + 1) = 1;", "assignment of read-only location"},
		{"*cip++ = 1;", "assignment of read-only location"},
		{"cip = 0; cip++;", ""},
		{"int *const p = &var; *p = 1; p[0]++;", ""},
		{"int *const p = &var; p = 0;", "assignment of read-only variable 'p'"},
		{"int *const p = &var; p++;", "increment of read-only variable 'p'"},
		{"int *const *p = 0; **p = 1; p = 0;", ""},
		{"int *const *p = 0; *p = 0;", "assignment of read-only location"},
		{"int **const p = 0; *p = 0;", ""},
		{"const int *const p = &var; *p = 1;", "assignment of read-only location"},
		{"const int (*p)[2] = two; (*p)[0] = 1;", "assignment of read-only location"},
		{"const int (*p)[2] = two; p++;", ""},
		{"*(int *)cip = 1;", ""},
		{"*(const int *)&var = 1;", "assignment of read-only location"},
		{"void (*const f)(void) = fn; f = 0;", "assignment of read-only variable 'f'"},
		{"void (*const f)(void) = fn; f();", ""},
		{"*(cond ? cip : &var) = 1;", "assignment of read-only location"},
		{"*(cond ? &var : cip) = 1;", "assignment of read-only location"},
		{"*(cond ? 0 : cip) = 1;", "assignment of read-only location"},
		{"*(cond ? &var : &var) = 1;", ""},
		{"*(0, cip) = 1;", "assignment of read-only location"},
		{"*&arr[1] = 1;", "assignment of read-only location"},
		// structs
		{"cs.a = 1;", "assignment of member 'a' in read-only object"},
		{"cs.arr[0] = 1;", "assignment of read-only location"},
		{"cs.m[1][1] = 1;", "assignment of read-only location"},
		{"cs.in.x = 1;", "assignment of member 'x' in read-only object"},
		{"cs.bits = 1;", "assignment of member 'bits' in read-only object"},
		{"cs.bits++;", "increment of member 'bits' in read-only object"},
		{"*cs.p = 1;", ""},
		{"cs.p = 0;", "assignment of member 'p' in read-only object"},
		{"pcs->a = 1;", "assignment of member 'a' in read-only object"},
		{"pcs->arr[2] = 1;", "assignment of read-only location"},
		{"pcs->in.x = 1;", "assignment of member 'x' in read-only object"},
		{"(*pcs).a = 1;", "assignment of member 'a' in read-only object"},
		{"pcs[1].a = 1;", "assignment of member 'a' in read-only object"},
		{"((struct S *)pcs)->a = 1;", ""},
		{"s.a = 1; s.arr[1] = 1; s.in.x = 1; s.bits = 1; ps->a = 1;", ""},
		{"s.s[0] = 1;", "assignment of read-only location"},
		{"*s.pc = 1;", "assignment of read-only location"},
		{"s.pc = 0;", ""},
		{"HasConst h = {0}; h.c = 1;", "assignment of read-only member 'c'"},
		{"HasConst h = {0}; h.a = 1; *h.p = 1;", ""},
		// a struct with a const member cannot be assigned as a whole
		{"HasConst h = {0}, k = h; h = k;", "assignment of read-only variable 'h'"},
		{"HasConst h = {0}, *p = &h; *p = h;", "assignment of read-only location"},
		{"struct Outer o = {0}, k = o; o = k;", "assignment of read-only variable 'o'"},
		{"struct Outer o = {0}; o.h[0] = o.h[1];", "assignment of read-only location"},
		{"struct Outer o = {0}; o.n = 1;", ""},
		{"union U u = {0}, v = u; u = v;", "assignment of read-only variable 'u'"},
		{"union U u = {0}; u.i = 1;", ""},
		{"pl = pl2;", ""},
		// compound literals and typeof
		{"(const int){1} = 2;", "assignment of read-only location"},
		{"((const struct Plain){1}).a = 2;", "assignment of member 'a' in read-only object"},
		{"(int){1} = 2;", ""},
		{"__typeof__(const int) x = 1; x = 2;", "assignment of read-only variable 'x'"},
		{"__typeof__(ext) x = 1; x = 2;", "assignment of read-only variable 'x'"},
		{"const __typeof__(var) x = 1; x = 2;", "assignment of read-only variable 'x'"},
		{"__typeof__(*cip) x = 1; x = 2;", "assignment of read-only variable 'x'"},
		{"__typeof__(cs.a) x = 1; x = 2;", "assignment of read-only variable 'x'"},
		{"__typeof__(ext + 0) x = 1; x = 2;", ""},
		{"__typeof__(+ext) x = 1; x = 2;", ""},
		{"__typeof__((int)ext) x = 1; x = 2;", ""},
		{"AI x = 1; x = 2; x++;", ""},
		{"const AI x = 1; x = 2;", "assignment of read-only variable 'x'"},
		{"const AI x = 1; __typeof__(x + 0) y = x; y = 2;", ""},
		{"const AI x = 1; __typeof__(x) y = x; y = 2;", "assignment of read-only variable 'y'"},
		{"ACI x = 1; x = 2;", "assignment of read-only variable 'x'"},
		{"__typeof__(arr) x = {1}; x[0] = 2;", "assignment of read-only location"},
		// values that come from const objects
		{"int x = ext; x = arr[0]; x = cs.a; x++;", ""},
		{"struct S t = cs; t.a = 1;", ""},
		{"const int x = 1, *p = &x; p = &ext; (void)*p;", ""},
		{"const struct Plain x = {.a = 1, .pc = arr}, y = x; (void)y;", ""},
	} {
		src := constStoreDecls + "void test(const int cp, int *const qp, const int ca[], const int *cip) {\n" + tt.body + "\n}\n"
		got := compileError(t, src)
		if (tt.want == "") != (got == "") || !strings.Contains(got, tt.want) {
			t.Errorf("%s\n\tgot %q, want %q", tt.body, got, tt.want)
		}
		if checkGCC {
			checkGCCError(t, src, tt.body, tt.want)
		}
	}
}

// TestConstStoreParameterQualifier: "[const]" makes the parameter const.
func TestConstStoreParameterQualifier(t *testing.T) {
	for _, tt := range []struct{ src, want string }{
		{"void f(int a[const]) { a = 0; }", "assignment of read-only parameter 'a'"},
		{"void f(int a[const 3]) { a++; }", "increment of read-only parameter 'a'"},
		{"void f(int a[static const 3]) { a++; }", "increment of read-only parameter 'a'"},
		{"void f(int a[const 3]) { a[0] = 0; }", ""},
		{"void f(int a[static 3]) { a++; }", ""},
		{"typedef int A3[3]; void f(const A3 a) { a[0] = 0; }", "assignment of read-only location"},
		{"typedef int A3[3]; void f(const A3 a) { a++; }", ""},
	} {
		got := compileError(t, tt.src)
		if (tt.want == "") != (got == "") || !strings.Contains(got, tt.want) {
			t.Errorf("%s\n\tgot %q, want %q", tt.src, got, tt.want)
		}
		if os.Getenv("GASTON_CHECK_GCC") != "" {
			checkGCCError(t, tt.src, tt.src, tt.want)
		}
	}
}

// TestConstStoreBitField: a const bit-field is as read-only as any other const
// member. This is not compared with gcc 13, which only warns when the
// bit-field is narrower than its type.
func TestConstStoreBitField(t *testing.T) {
	for _, tt := range [][2]string{
		{"s.cb = 1;", "assignment of read-only member 'cb'"},
		{"ps->cb++;", "increment of read-only member 'cb'"},
	} {
		if got := compileError(t, constStoreDecls+"void test(void) { "+tt[0]+" }"); !strings.Contains(got, tt[1]) {
			t.Errorf("%s\n\tgot %q, want %q", tt[0], got, tt[1])
		}
	}
}

var gccQuotes = regexp.MustCompile("[‘’]")

// checkGCCError checks that gcc -pedantic-errors reports want, or no error if
// want is "".
func checkGCCError(t *testing.T, src, name, want string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "a.c")
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("gcc", "-std=gnu17", "-pedantic-errors", "-fsyntax-only", file).CombinedOutput()
	msg := gccQuotes.ReplaceAllString(string(out), "'")
	if (err != nil) != (want != "") || !strings.Contains(msg, want) {
		t.Errorf("%s\n\tgcc says %s, want %q", name, msg, want)
	}
}
