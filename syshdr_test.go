package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// systemHeaderForms are declarations that ISO C does not allow and GNU C
// does, each an error in a program with -pedantic-errors.
var systemHeaderForms = []string{
	"char c1 = '\\q';",
	"void f2(void) { return (void)0; }",
	"struct s3 { int a; } v3 = { a: 1 };",
	"enum e4 { A4 }; enum e4;",
	"void f5(int *p, void (*f)(void)) { void *v = f; f = v; (void)p; }",
	"void f6(int x) { x ? f6(1) : 0; }",
	"struct s7 { int n; int a[]; } v7 = { 1, { 2, 3 } };",
	"f8() { return 0; }",
	"int f9() { return g9(); }",
	"static x10;",
	"int f11(a) { return a; }",
	"int f12(void) { return; }",
	"int;",
	"struct s14 { int; };",
	"int f15(void) { return sizeof(void) + sizeof(f15); }",
	"void *f16(void *p) { return p + 1; }",
	"void f17(void) { char c[2] = \"ab\"; char d[1] = \"ab\"; (void)c; (void)d; }",
	"struct s18 { int a };",
	"int a19[0]; int f19(int x) { return x ?: ({ 2; }); }",
	"__int128 v20; int a20[2] = { [0 ... 1] = 2 }; int v20b = 0b11;;",
	"const char *f21(void) { return \"\\e\\U00110000\"; }",
	"inline int v22; _Noreturn int w22;",
}

// TestSystemHeaderPedantic: -pedantic-errors makes errors of what gcc warns
// of, and gcc warns of nothing in a system header. So a system header may be
// written in GNU C, whatever the options of the program that includes it: the
// headers of the C library are, and a configure script that tries
// -pedantic-errors must not fail on them. Each form is in a header found with
// -isystem and in one that says "#pragma GCC system_header"; in the program
// itself it is the error that it was.
func TestSystemHeaderPedantic(t *testing.T) {
	files := map[string]string{}
	for i, src := range systemHeaderForms {
		files[fmt.Sprintf("inc/s%d.h", i)] = src + "\n"
		files[fmt.Sprintf("p%d.h", i)] = "int before;\n#pragma GCC system_header\n" + src + "\n"
		files[fmt.Sprintf("a%d.c", i)] = fmt.Sprintf("#include <s%d.h>\nint last;\n", i)
		files[fmt.Sprintf("b%d.c", i)] = fmt.Sprintf("#include \"p%d.h\"\nint last;\n", i)
		files[fmt.Sprintf("c%d.c", i)] = src + "\n"
	}
	dir := tree(t, files)
	for _, cc := range cppCompilers(t) {
		for i, src := range systemHeaderForms {
			for _, opts := range []string{"-pedantic-errors", "-std=c99 -pedantic-errors", "-pedantic -Wall -Wextra -Werror"} {
				for _, file := range []string{fmt.Sprintf("a%d.c", i), fmt.Sprintf("b%d.c", i)} {
					args := append(strings.Fields(opts), "-isystem", "inc", "-c", "-o", "/dev/null", file)
					if r := runIn(t, dir, cc, args...); r.status != 0 || r.stderr != "" {
						t.Errorf("%s %s: in a system header: %s: status %d\n%s", filepath.Base(cc), opts, src, r.status, r.stderr)
					}
				}
			}
			if r := runIn(t, dir, cc, "-pedantic-errors", "-c", "-o", "/dev/null", fmt.Sprintf("c%d.c", i)); r.status == 0 {
				t.Errorf("%s -pedantic-errors: in the program: %s: accepted", filepath.Base(cc), src)
			}
		}
	}
}

// TestSystemHeaderMacros: what a macro of a system header brings into the
// program is the header's, and what the program gives the macro is the
// program's. The preprocessor's own pedwarns, of the text of a string or
// character constant, are given where the macro is used.
func TestSystemHeaderMacros(t *testing.T) {
	const header = `#pragma GCC system_header
#define ELVIS(x) ((x) ?: 1)
#define ID(x) x
#define WRAP(e) (e)
#define STMT(x) ({ int y_ = (x); y_; })
#define RANGE(a, b) case a ... b
#define DECL(t, n) t n
#define ZERO int z0[0]
#define ZARR(n) int n[0]
#define INL(n) inline int n
#define BIG "\U00110000"
#define BIGC L'\U00110000'
#define ESC "\q"
#define ESCC '\q'
#define ESCE "\e"
static const char *direct = "\q\e\U00110000";
`
	const (
		elvis = "ISO C forbids omitting the middle term of a '?:' expression"
		big   = `\U00110000 is outside the UCS codespace`
		esc   = `unknown escape sequence: '\q'`
	)
	for _, tt := range []struct{ src, want string }{
		{"int f(int a) { return ELVIS(a); }", ""},
		{"int f(int a) { return ID(a ?: 1); }", elvis},
		{"int f(int a) { return WRAP(a ?: 2); }", elvis},
		{"int f(int a) { return STMT(a); }", ""},
		{"int f(int a) { return WRAP(ELVIS(STMT(a))); }", ""},
		{"int f(int x) { switch (x) { RANGE(1, 3): return 1; } return 0; }", ""},
		{"DECL(__int128, v);", "ISO C does not support '__int128' types"},
		{"DECL(int, a[0]);", "ISO C forbids zero-size array 'a'"},
		{"ZERO;", ""},
		{"ZARR(q);", "ISO C forbids zero-size array 'q'"},
		{"INL(v);", "variable 'v' declared 'inline'"},
		{"const char *s = BIG;", big},
		{"int c = BIGC;", big},
		{`const char *s = ID("\U00110000");`, big},
		{"const char *s = ESC;", esc},
		{"int c = ESCC;", esc},
		{`int c = ID('\q');`, esc},
		{"const char *s = ESCE;", `non-ISO-standard escape sequence, '\e'`},
	} {
		dir := tree(t, map[string]string{"sys.h": header, "t.c": "#include \"sys.h\"\n" + tt.src + "\n"})
		var want []string
		if tt.want != "" {
			want = []string{"t.c:2 " + tt.want}
		}
		for _, cc := range cppCompilers(t) {
			for _, opts := range []string{"-pedantic", "-pedantic-errors"} {
				status, got := inlineSaidOf(t, dir, cc, "t.c", opts)
				got = slices.DeleteFunc(got, func(s string) bool { return strings.Contains(s, " note: ") })
				if !slices.Equal(got, want) || (status != 0) != (want != nil && opts == "-pedantic-errors") {
					t.Errorf("%s %s: %s: status %d, said %q, want %q", filepath.Base(cc), opts, tt.src, status, got, want)
				}
			}
		}
	}
}
