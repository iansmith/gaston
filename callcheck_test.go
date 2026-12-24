package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

const callDecls = `
int f0(void), f1(int), f2(int, double), fv(const char *, ...), old();
typedef int fn_t(int);
fn_t ft;
struct S { int (*m)(int); fn_t *t; int (*arr[2])(int); int (*o)(); int (*v)(int, ...); } s, *ps;
int (*p0)(void) = f0, (*p1)(int) = f1, (**pp)(int) = &p1, (*po)() = f1;
int (*ret(void))(int);
int def(int a) { return a; }
int both(int); int both();
int both2(); int both2(int);
int both3(void); int both3() { return 0; }
int emptydef() { return 0; }
extern __typeof__(old) told;
extern __typeof__(f1) tf1;
`

// TestCallArgCount: a call must have as many arguments as the prototype has
// parameters. want is "" for valid calls. With GASTON_CHECK_GCC set, gcc must
// agree on which calls are errors.
func TestCallArgCount(t *testing.T) {
	for _, tt := range []struct{ call, want string }{
		{"f0()", ""},
		{"f0(1)", "'f0' expects 0 args, got 1"},
		{"f1(1)", ""},
		{"f1()", "'f1' expects 1 args, got 0"},
		{"f1(1, 2)", "'f1' expects 1 args, got 2"},
		{"(f1)(1, 2)", "expects 1 args, got 2"},
		{"(&f1)(1, 2)", "expects 1 args, got 2"},
		{"(*f1)()", "'f1' expects 1 args, got 0"},
		{"f2(1, 2)", ""},
		{"f2(1)", "'f2' expects 2 args, got 1"},
		{"f2(1, 2, 3)", "'f2' expects 2 args, got 3"},
		{"f2((1, 2), 3)", ""},
		{"f2((1, 2, 3))", "'f2' expects 2 args, got 1"},
		{"def(1, 2)", "'def' expects 1 args, got 2"},
		{"ft(1)", ""},
		{"ft(1, 2)", "'ft' expects 1 args, got 2"},
		// variable arguments
		{"fv(\"\")", ""},
		{"fv(\"\", 1, 2.0)", ""},
		{"fv()", "'fv' expects at least 1 args, got 0"},
		{"s.v(1, 2, 3)", ""},
		{"s.v()", "'v' expects at least 1 args, got 0"},
		// no prototype
		{"old() + old(1) + old(1, 2.0)", ""},
		{"emptydef(1, 2)", ""},
		{"po(1, 2) + (*po)()", ""},
		{"s.o(1, 2, 3)", ""},
		{"told(1, 2)", ""},
		{"((int (*)())f1)(1, 2)", ""},
		// a prototype counts in whatever order the declarations are
		{"both(1)", ""},
		{"both(1, 2)", "'both' expects 1 args, got 2"},
		{"both2(1)", ""},
		{"both2(1, 2)", "'both2' expects 1 args, got 2"},
		{"both3(1)", "'both3' expects 0 args, got 1"},
		// pointers
		{"p0() + p1(1) + (*p1)(1) + (**p1)(1) + (*pp)(1) + (**pp)(1)", ""},
		{"p0(1)", "'p0' expects 0 args, got 1"},
		{"p1()", "'p1' expects 1 args, got 0"},
		{"p1(1, 2)", "'p1' expects 1 args, got 2"},
		{"(*p1)(1, 2)", "'p1' expects 1 args, got 2"},
		{"(*pp)(1, 2)", "'pp' expects 1 args, got 2"},
		{"s.m(1) + ps->m(1) + s.t(1) + s.arr[1](1)", ""},
		{"s.m()", "'m' expects 1 args, got 0"},
		{"ps->m(1, 2)", "'m' expects 1 args, got 2"},
		{"(*ps->t)(1, 2)", "'t' expects 1 args, got 2"},
		{"s.arr[1](1, 2)", "called function expects 1 args, got 2"},
		{"ret()(1)", ""},
		{"ret()(1, 2)", "called function expects 1 args, got 2"},
		{"((int (*)(void))f1)(1)", "called function expects 0 args, got 1"},
		{"(1 ? f1 : ft)(1, 2)", "called function expects 1 args, got 2"},
		{"param(1)", ""},
		{"param()", "'param' expects 1 args, got 0"},
		{"tf1(1, 2)", "'tf1' expects 1 args, got 2"},
		{"({ int (*p1)(void) = f0; p1(1); })", "'p1' expects 0 args, got 1"},
		{"({ int inner(int, int); inner(1); })", "'inner' expects 2 args, got 1"},
		// builtins
		{"__builtin_popcount(1, 2)", "'__builtin_popcount' expects 1 args, got 2"},
		{"__builtin_expect(1)", "'__builtin_expect' expects 2 args, got 1"},
		{"__builtin_abs(1, 2)", "'__builtin_abs' expects 1 args, got 2"},
	} {
		src := callDecls + "int g(int param(int)) { return " + tt.call + "; }\n"
		got := compileError(t, src)
		if (tt.want == "") != (got == "") || !strings.Contains(got, tt.want) {
			t.Errorf("%s\n\tgot %q, want %q", tt.call, got, tt.want)
		}
		if os.Getenv("GASTON_CHECK_GCC") != "" {
			checkGCCAccepts(t, src, tt.call, tt.want == "")
		}
	}
}

// TestCallArgCountPermissive: a wrong number of arguments is an error with
// -fpermissive too, as in gcc. Only a function without a prototype takes any.
func TestCallArgCountPermissive(t *testing.T) {
	permissive = true
	defer func() { permissive = false }()
	for call, ok := range map[string]bool{
		"f1(1)": true, "undeclared(1, 2)": true,
		"f1()": false, "f1(1, 2)": false, "p1(1, 2)": false, "s.m()": false, "fv()": false,
		"__builtin_popcount()": false, "__builtin_popcount(1, 2)": false,
	} {
		src := callDecls + "int g(void) { return " + call + "; }"
		if got := compileError(t, src); (got == "") != ok {
			t.Errorf("%s: got %q", call, got)
		}
		if os.Getenv("GASTON_CHECK_GCC") != "" {
			checkGCCAccepts(t, src, call, ok)
		}
	}
}

// TestDeclarationOfPredeclared: the program's own declaration of a function
// that gaston predeclares is the one that counts.
func TestDeclarationOfPredeclared(t *testing.T) {
	for _, tt := range []struct{ src, want string }{
		{"int output(int a, int b) { return a + b; } int g(void) { return output(1, 2); }", ""},
		{"int output(int, int); int g(void) { return output(1); }", "'output' expects 2 args, got 1"},
		{"void *malloc(); void *g(void) { return malloc(1); }", ""},
	} {
		if got := compileError(t, tt.src); (tt.want == "") != (got == "") || !strings.Contains(got, tt.want) {
			t.Errorf("%s\n\tgot %q, want %q", tt.src, got, tt.want)
		}
	}
}

// checkGCCAccepts checks whether gcc accepts src.
func checkGCCAccepts(t *testing.T, src, name string, want bool) {
	t.Helper()
	cmd := exec.Command("gcc", "-std=gnu11", "-w", "-fsyntax-only", "-x", "c", "-")
	cmd.Stdin = strings.NewReader(src)
	if out, err := cmd.CombinedOutput(); (err == nil) != want {
		t.Errorf("%s: gcc disagrees: %v %s", name, err, out)
	}
}
