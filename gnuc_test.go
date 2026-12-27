package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// gnuModes are the options under which every form of gnuForms is compiled:
// GCC says nothing of GNU C until it is pedantic, and C23 has some of it.
var gnuModes = [][]string{
	nil,
	{"-pedantic"},
	{"-pedantic-errors"},
	{"-std=c2x", "-pedantic-errors"},
	{"-std=c99", "-pedantic-errors"},
	{"-std=gnu89", "-pedantic-errors"},
}

// gnuCases has, for every form, translation units with what the compiler does
// with each in gnuModes: '.' is silence, 'w' a warning and 'E' an error. The
// message is that of the form, but for 'e': an error that is another form's.
var gnuCases = map[gnuSyntax][]struct{ src, want string }{
	rangeDesignator: {
		{"int a[4] = { [1 ... 2] = 5 };", ".wEEEE"},
		{"struct s { int a[4]; } v = { .a[1 ... 2] = 3 };", ".wEEEE"},
	},
	rangeCase: {
		{"int f(int x) { switch (x) { case 1 ... 3: return 1; } return 0; }", ".wEEEE"},
		{"int f(int x) { switch (x) { case 2 ... 2: return 1; case 'a' ... 'z': return 2; } return 0; }", ".wEEEE"},
	},
	omittedOperand: {
		{"int f(int x) { return x ?: 2; }", ".wEEEE"},
		{"int f(int x) { return x ? : 2; }", ".wEEEE"},
	},
	nestedFunction: {
		{"int f(int x) { int g(int y) { return x + y; } return g(1); }", ".wEEEE"},
	},
	nestedStorage: {
		{"int f(int x) { auto int g(int); { int h(void) { return x; } h(); } int g(int y) { return x + y; } return g(1); }", ".wEEEE"},
	},
	statementExpr: {
		{"int f(int x) { return ({ int y = x; y + 1; }); }", ".wEEEE"},
	},
	labelAddress: {
		{"int f(void) { void *p = &&l; l: return p != 0; }", ".wEEEE"},
	},
	computedGoto: {
		{"void f(void *p) { goto *p; }", ".wEEEE"},
	},
	emptyBraces: {
		{"int a[2] = { };", ".wE.EE"},
		{"struct s { int a; }; int f(void) { struct s v = { }; return v.a; }", ".wE.EE"},
		{"struct s { int a; }; int f(void) { return ((struct s) { }).a; }", ".wE.EE"},
	},
	fileSemicolon: {
		{"int x;;", ".wEEEE"},
		{";", ".wEEEE"},
		{"int f(void) { return 0; };", ".wEEEE"},
	},
	labelAtEnd: {
		{"void f(void) { goto l; l: }", ".wE.EE"},
		{"void f(void) { goto a; a: b: }", ".wE.EE"},
		{"void f(int x) { switch (x) { case 1: default: } }", ".wE.EE"},
		{"void f(void) { for (;;) { goto l; l: } }", ".wE.EE"},
	},
	labelOnDeclaration: {
		{"int f(void) { goto l; l: int x = 1; return x; }", ".wE.EE"},
		{"int f(int x) { switch (x) { case 1: int y; y = 2; return y; } return 0; }", ".wE.EE"},
		{"int f(void) { goto l; l: typedef int T; return sizeof(T); }", ".wE.EE"},
	},
	labelDeclaration: {
		{"void f(void) { __label__ a; goto a; a:; }", ".wEEEE"},
		{"int f(int x) { __label__ a, b; __label__ c; if (x) goto a; goto b; a: return 1; b: goto c; c: return ({ __label__ d; goto d; d: 2; }); }", ".wEEEE"},
	},
	emptyUnit: {
		{"", ".wEEEE"},
		{"/* nothing */", ".wEEEE"},
		{"#if 0\nint x;\n#endif", ".wEEEE"},
		{"#pragma STDC FP_CONTRACT ON", ".wEEEE"},
		{"#pragma no such pragma", ".wEEEE"},
		{"#pragma GCC poison gets", ".wEEEE"},
		{"#define NOTHING\nNOTHING", ".wEEEE"},
	},
	functionName: {
		{"const char *f(void) { return __FUNCTION__; }", ".wEEEE"},
		{"const char *f(void) { return __PRETTY_FUNCTION__; }", ".wEEEE"},
	},
	functionNameC90: {
		{"const char *f(void) { return __func__; }", ".....E"},
	},
	boolC90: {
		{"_Bool b;", ".....E"},
		{"int f(void) { return sizeof(_Bool); }", ".....E"},
		{"#define B _Bool\nB f(B x) { return (B)x; }", ".....E"},
		{"__extension__ _Bool b;", "......"},
		{"#include <stdbool.h>\nbool b = true;", "......"},
	},
	fixedBase: {
		{"enum e : short { A };", ".wE.EE"},
		{"enum e : long;", ".wE.EE"},
		{"struct s { enum : char { A } x; enum { B } : 3; };", ".wE.EE"},
		{"__extension__ enum e : short { A };", "......"},
	},
	onlyEllipsis: {
		{"int f(...);", ".wE.EE"},
		{"int f(int (*p)(...), int g(...)) { return p(1); }", ".wE.EE"},
		{"__extension__ int f(...);", "......"},
	},
	literalStorage: {
		{"int *p = (static int[]){1, 2};", ".wE.Ee"},
		{"int f(void) { return (register const int){1}; }", ".wE.Ee"},
	},
	compoundLiteral: {
		{"int *f(void) { return (int[]){1, 2}; }", ".....E"},
		{"int f(void) { return (int){1}; }", ".....E"},
	},
	complexC90: {
		{"double _Complex c;", ".....E"},
		{"__complex__ double c;", ".....E"},
		{"__complex float f(float _Complex x) { return x; }", ".....E"},
		{"__extension__ _Complex double c;", "......"},
		{"#include <complex.h>\nint i;", "......"},
	},
	complexInteger: {
		{"_Complex int c;", ".wEEEE"},
		{"int _Complex long unsigned f(__complex__ char c);", ".wEEEE"},
		{"int f(void) { return sizeof(_Complex int); }", ".wEEEE"},
		{"int f(void) { return __real__ (_Complex short)5; }", ".wEEEE"},
		{"struct s { signed _Complex c; };", ".wEEEE"},
		{"typedef __typeof__(_Complex int) T;", ".wEEEE"},
		{"__extension__ typedef _Complex int T; T a;", "......"},
		{"__extension__ _Complex float c;", "......"},
	},
	plainComplex: {
		{"_Complex c;", ".wEEEE"},
		{"int f(void) { const __complex__ *p = 0; return !p; }", ".wEEEE"},
		{"int f(void) { return sizeof(_Complex); }", ".wEEEE"},
		{"__extension__ _Complex double c;", "......"},
	},
	flexibleC90: {
		{"struct fam { int n; int a[]; };", ".....E"},
		{"typedef int A[]; struct s { int n; A a; };", ".....E"},
		{"struct s { int n; int (*a)[]; };", "......"},
		{"struct s { int n; __extension__ int a[]; };", "......"},
	},
	forwardParams: {
		{"int f(int n; int a[n], int n) { return a[0] + n; }", ".wEEEE"},
		{"int f(int n, int m; int a[n][m], int m, int n);", ".wEEEE"},
		{"int f(int n; int m; int a[n][m], int m, int n);", ".wEEEE"},
		{"int f(int n;);", ".wEEEE"},
	},
	arrayWordsC90: {
		{"void f(int n, int a[static 2]);", ".....E"},
		{"void f(int a[const], int [static const 3], int b[volatile __restrict static 1]);", ".....E"},
		{"void f(int a[const *]);", ".....E"},
		{"__extension__ void f(int a[const]);", "......"},
	},
	starC90: {
		{"void f(int a[*]);", ".....E"},
		{"int f(int (*)[*]);", ".....E"},
		{"void f(int a[const *]);", ".....E"},
		{"int f(int n, int *p, int a[const *p]);", ".....e"},
	},
	enumComma: {
		{"enum e { A, B, };", ".....E"},
		{"int f(void) { return sizeof(enum { A = 1, }); }", ".....E"},
		{"__extension__ enum e { A, };", "......"},
		{"enum e { A, B }; int a[] = { 1, 2, };", "......"},
	},
	unnamedMember: {
		{"struct s { struct { int a; }; };", "....EE"},
		{"union u { int b; struct { int a; } __attribute__((packed)); };", "....EE"},
		{"struct s { int n; __extension__ union { int a; struct { int b; }; }; };", "......"},
		{"struct s { struct t { int b; } t; int c; };", "......"},
	},
	typedefAgain: {
		{"typedef int T; typedef int T;", "....EE"},
		{"typedef struct s S; int f(void) { typedef int T; typedef int T; return 0; }", "....EE"},
		{"typedef struct s S; typedef struct s S, *P;", "....EE"},
		{"typedef int T; int f(void) { typedef int T; return 0; }", "......"},
		{"__extension__ typedef int T; __extension__ typedef int T;", "......"},
		{"#include <stddef.h>\ntypedef __SIZE_TYPE__ size_t;", "......"},
		{"typedef __SIZE_TYPE__ size_t;\n#include <stddef.h>", "......"},
	},
	duplicateWord: {
		{"const const int x = 1;", ".....E"},
		{"int volatile __volatile__ x;", ".....E"},
		{"int *const *__restrict __restrict__ p;", ".....E"},
		{"void f(int a[const volatile const 3]);", ".....E"},
		{"const int *const p = 0;", "......"},
	},
	duplicateQual: {
		{"typedef const int C; const C x = 1;", ".....E"},
		{"typedef const int C[2]; int f(const C x);", ".....E"},
		{"typedef volatile int C; int n = sizeof(volatile C);", ".....E"},
		{"typedef const int C; volatile C x = 1;", "......"},
	},
	designatorC90: {
		{"struct { int a, b; } x = { .a = 1 };", ".....E"},
		{"int a[2][2] = { [1][1] = 1 };", ".....E"},
		{"int f(void) { return ((struct { int a, b; }){ .b = 1 }).b; }", ".....E"},
		{"int f(void) { __extension__ int a[2] = { [1] = 1 }; return a[0]; }", "......"},
	},
	int128Type: {
		{"__int128 x;", ".wEEEE"},
		{"int f(void) { return sizeof(unsigned __int128); }", ".wEEEE"},
	},
	zeroSizeArray: {
		{"int a[0];", ".wEEEE"},
		{"struct s { int n; int d[0]; };", ".wEEEE"},
		{"typedef int T[1 - 1];", ".wEEEE"},
		{"int f(int a[0]) { return a != 0; }", ".wEEEE"},
		{"void f(int a[0]);", ".wEEEE"},
		{"void f(int a[static 0]);", ".wEEEE"},
		{"void f(int a[const 0]) { }", ".wEEEE"},
	},
	zeroSizeType: {
		{"int f(void) { return sizeof(int[0]); }", ".wEEEE"},
	},
	noMembers: {
		{"struct s { };", ".wEEEE"},
		{"union u { };", ".wEEEE"},
		{"struct s { struct { } e; int a; };", ".wEEEE"},
	},
	noNamedMembers: {
		{"struct s { int : 3; };", ".wEEEE"},
		{"union u { int : 3; };", ".wEEEE"},
	},
	enumForward: {
		{"enum e *p;", ".wEEEE"},
		{"enum e; enum e { A };", ".wEEEE"},
		{"struct s { enum e *m; };", ".wEEEE"},
	},
	wideEnumerator: {
		{"enum e { A = 0x100000000 };", ".wE.EE"},
		{"enum e { A = 0x7fffffff, B };", ".wE.EE"},
		{"enum e { A = 0x80000000u };", ".wE.EE"},
		{"enum e { A = -0x7fffffff - 2L };", ".wE.EE"},
	},
	gnuEscape: {
		{`char *s = "\e[0m";`, ".wEEEE"},
		{`int c = '\E';`, ".wEEEE"},
		{"#if '\\e' == 27\nint x;\n#endif", ".wEEEE"},
	},
	mdEscape: {
		{`char *s = "\(";`, ".wEEEE"},
		{`char s[] = "\{\[\%";`, ".wEEEE"},
		{"#if '\\%' == 37\nint x;\n#endif", ".wEEEE"},
	},
	alignofExpr: {
		{"int a; int f(void) { return _Alignof(a); }", ".wEEEE"},
		{"int f(int x) { return _Alignof x; }", ".wEEEE"},
		{"struct s { int k; } v; int f(void) { return _Alignof(v.k) + _Alignof(struct s); }", ".wEEEE"},
	},
	assertString: {
		{"_Static_assert(1);", ".wE.ee"},
		{"struct s { int a; _Static_assert(1); };", ".wE.ee"},
		{"void f(void) { _Static_assert(sizeof(int) == 4); }", ".wE.ee"},
	},
	flexibleUse: {
		{flexible + "struct outer { struct fl f; int k; };", ".wEEEE"},
		{flexible + "struct last { int k; struct fl f; };", ".wEEEE"},
		{flexible + "struct fl a[2];", ".wEEEE"},
		{flexible + "typedef struct fl T; T a[1];", ".wEEEE"},
		{flexible + "void f(struct fl a[2]);", ".wEEEE"},
		{flexible + "struct fl (*p)[2];", ".wEEEE"},
		{flexible + "union u { struct fl f; int k; }; struct w { union u m; int k; };", ".wEEEE"},
		{flexible + "union u { struct fl f; int k; } a[2];", ".wEEEE"},
		{flexible + "void f(void) { struct in { struct fl f; } v; (void)v; }", ".wEEEE"},
		{flexible + "struct outer { __extension__ struct fl f; int k; };", ".wEEEE"},
	},
	c11Word: {
		{"int f(void) { return _Generic(1, int: 1, default: 2); }", "....EE"},
		{"_Noreturn void f(void);", "....EE"},
		{"_Noreturn void f(void), g(void);", "....EE"},
		{"_Noreturn void f(void) { for (;;) { } }", "....EE"},
		{"void f(void) { _Noreturn void g(void); g(); }", "....EE"},
		{"_Static_assert(1, \"said\");", "....EE"},
		{"_Alignas(8) int z;", "....EE"},
		{"_Thread_local int t;", "....EE"},
		{"int f(void) { return _Alignof(int); }", "....EE"},
	},
	c11Qualifier: {
		{"_Atomic int a;", "....EE"},
		{"int *_Atomic p;", "....EE"},
	},
	binaryConstant: {
		{"int a = 0b101;", ".wE.EE"},
		{"unsigned long c = 0B1UL + 0b0;", ".wE.EE"},
		{"enum { K = 0b111 }; int h[0b10];", ".wE.EE"},
		{"#define BITS 0b11\nint x = BITS;", ".wE.EE"},
		{"#define F(x) x\nint x = F(0b1);", ".wE.EE"},
		{"#if 0b11 == 3\nint x;\n#endif", ".wE.EE"},
		{"#if 0 && 0b1\n#endif\nint x;", ".wE.EE"}, // evaluated or not
		{"#define BITS 0b11\n#if BITS\nint x;\n#endif", ".wE.EE"},
	},
	imaginaryConstant: {
		{"double _Complex z = 1.0i;", ".wEEEE"},
		{"float _Complex y = 2.0fj + 1i;\nlong double _Complex w = 3.0iL + 4jUL;", ".wEEEE"},
		{"#define IM 6.0i\ndouble _Complex u = IM;", ".wEEEE"},
		{"__extension__ double _Complex v = 5.0i;", "......"},
	},
	omittedName: {
		{"int f(int) { return 0; }", ".wE.EE"},
		{"int g(int a, char *) { return a; }\nint k(int (*)(int), int [2], ...) { return 0; }", ".wE.EE"},
		{"typedef int T;\nint m(T, int b) { return b; }", ".wE.EE"},
		{"void h(void) { }\nint d(int, char *);\nint n(int a) { int (*p)(int) = n; return p ? a : 0; }", "......"},
		{"__extension__ int e(int) { return 0; }", "......"},
	},
	stdAttributes: {
		{"[[maybe_unused]] int a;", ".wE.EE"},
		{"struct [[deprecated]] s { int m [[maybe_unused]]; };", ".wE.EE"},
		{"void f(int c) { [[maybe_unused]] int a; switch (c) { case 1: c++; [[fallthrough]]; default: c--; } }", ".wE.EE"},
	},
}

// flexible declares a struct that ends in a flexible array member.
const flexible = "struct fl { int n; int d[]; };\n"

// gnuQuiet is what none of gnuModes but the last has anything to say of: the
// forms where __extension__ marks them, and ISO C that looks like them. C90
// has neither // nor a declaration after a statement. A pragma that the
// compiler reads is not nothing.
var gnuQuiet = []string{
	"__extension__ int a[0];",
	"__extension__ struct s { };",
	"__extension__ typedef __int128 T;\n__extension__ typedef unsigned __int128 U;",
	"int f(int x) { return __extension__ ({ ({ x; }); }); }",
	"int f(int x) { __extension__ int a[0]; return __extension__ (x ?: 2) + __extension__ sizeof(int[0]) + sizeof a; }",
	"__extension__ int v[2] = { [0 ... 1] = 1 };",
	"__extension__ ;",
	"char *s = __extension__ \"\\e\";\nint c = __extension__ '\\e';",
	"__int128_t x; __uint128_t y;",
	"enum e { A = 0x7fffffff, B = -0x7fffffff - 1 }; enum e v, *p; int f(void) { return sizeof(enum e); }",
	"int f(int x) { goto l; l: ; return x; }",
	"int f(int x) { switch (x) { case 1: ; default: return 1; } }",
	"int f(int x) { goto l; l: return x ? 1 : 2; }",
	"int a[1]; int b[2] = { [1] = 5 }; struct s { int a; int : 3; };",
	"int f(void) { static const char s[] = \"\\a\\b\\f\\n\\r\\t\\v\\\\\\'\\\"\\?\\0\\x1b\"; return s[0]; }",
	"int a; int f(void) { return __alignof__(a) + __alignof(a) + __alignof__ a + __alignof__(int); }",
	"int a; int f(void) { return __extension__ _Alignof(a); }",
	"__extension__ int a = 0b11;",
	"int a = __extension__ 0b11;",
	"int a = __extension__ (0b1 + 0b10);",
	"#define STR(x) #x\nconst char *s = STR(0b11);", // no number
	"#if 0\nint z = 0b1;\n#endif\nint x;",
	"__extension__ _Static_assert(1);",
	flexible + "union u { struct fl f; int k; }; struct fl *p, one; struct ptrs { struct fl *p; union u *q; struct fl **r; };",
	flexible + "__extension__ struct outer { struct fl f; int k; };\n__extension__ struct fl a[2];",
	"struct fl { int n; int d[1]; }; struct outer { struct fl f; int k; }; struct fl a[2];",
	"#pragma pack(1)",
	"#pragma pack(push, 2)\n#pragma pack(pop)",
	"#pragma GCC visibility push(hidden)\n#pragma GCC visibility pop",
	"#pragma GCC diagnostic ignored \"-Wunused\"",
	"#pragma GCC optimize(\"O2\")",
	"_Pragma(\"pack(1)\")",
}

// gnuCompile runs cc on src under the options mode. It returns '.', 'w' or 'E'
// and what the compiler wrote.
func gnuCompile(t *testing.T, cc, src string, mode []string) (byte, string) {
	t.Helper()
	dir := tree(t, map[string]string{"t.c": src + "\n"})
	r := runIn(t, dir, cc, append(append([]string{}, mode...), "-c", "-o", os.DevNull, "t.c")...)
	switch {
	case r.status != 0:
		return 'E', r.stderr
	case strings.Contains(r.stderr, "warning:"):
		return 'w', r.stderr
	}
	return '.', r.stderr
}

// TestGnuSyntax: every form of GNU C in gnuForms is what it is to gcc 13 in
// each mode, and has gcc's words.
func TestGnuSyntax(t *testing.T) {
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	check := func(t *testing.T, form gnuSyntax, src, want string) {
		t.Helper()
		if len(want) != len(gnuModes) {
			t.Fatalf("%s: %d verdicts for %d modes", src, len(want), len(gnuModes))
		}
		for _, cc := range compilers {
			for i, mode := range gnuModes {
				got, said := gnuCompile(t, cc, src, mode)
				if got == 'E' && want[i] == 'e' {
					continue // another form's
				}
				if got != want[i] {
					t.Errorf("%s %v: %s\n\tgot %c, want %c: %s", filepath.Base(cc), mode, src, got, want[i], said)
				}
				if want[i] == '.' {
					continue
				}
				// The message without what names the word.
				for _, part := range strings.FieldsFunc(gnuForms[form].says, func(r rune) bool { return r == '%' }) {
					part = strings.TrimLeft(part, "sc")
					if !strings.Contains(said, part) {
						t.Errorf("%s %v: %s\n\tgot %q, want %q", filepath.Base(cc), mode, src, said, part)
					}
				}
			}
		}
	}
	for form := gnuSyntax(0); form < nGnuSyntax; form++ {
		if gnuForms[form].says == "" || len(gnuCases[form]) == 0 {
			t.Errorf("form %d: no message or no case", form)
		}
		t.Run(gnuForms[form].says, func(t *testing.T) {
			t.Parallel()
			for _, tt := range gnuCases[form] {
				check(t, form, tt.src, tt.want)
			}
		})
	}
	for _, src := range gnuQuiet {
		for _, cc := range compilers {
			for _, mode := range gnuModes[:len(gnuModes)-1] {
				if got, said := gnuCompile(t, cc, src, mode); got != '.' {
					t.Errorf("%s %v: %s\n\tgot %c: %s", filepath.Base(cc), mode, src, got, said)
				}
			}
		}
	}
}

// TestGnuSyntaxSystemHeader: a system header may be GNU C to a pedantic
// compiler, and so may what a macro of it expands to, but for the escape
// sequences of its strings, which are read where the macro is used, and for
// _Noreturn, which is the declared function's. A binary constant is the
// file's that has its digits: the header's in the header's macro, the
// program's in the argument of one.
func TestGnuSyntaxSystemHeader(t *testing.T) {
	bin := driverBin(t)
	header := "struct none { };\nextern int tail[0];\n__int128 wide;\nenum later *forward;;\n" +
		"struct fl { int n; int d[]; };\nstruct holds { struct fl f; int k; };\n_Static_assert(1);\n" +
		"#define LAST(x) ({ (x) ?: 1; })\n#define NONE { }\n#define ESC \"\\e\"\n#define ALIGN(x) _Alignof(x)\n" +
		"#define ALIGNED(n) _Alignas(n)\n#define KIND(x) _Generic(x, int: 1, default: 2)\n#define NEVER _Noreturn\n" +
		"static inline const char *esc(void) { return \"\\e\"; }\n" +
		"#define BITS 0b11\n#define SAME(x) x\nstatic int bits = 0b1;\n#if 0b1\n#endif\n"
	dir := tree(t, map[string]string{
		"sys/s.h": header,
		"a.c":     "#include <s.h>\nint f(int x) { return LAST(x) + ALIGN(x); }\nint v[2] = NONE;\n",
		"b.c":     "#include <s.h>\nconst char *g(void) { return ESC; }\n",
		"c.c":     "#include <s.h>\nALIGNED(8) int z;\nint g(int x) { return KIND(x); }\n",
		"d.c":     "#include <s.h>\nNEVER void g(void);\n",
		"e.c":     "#include <s.h>\nint w = BITS;\n#if BITS\n#endif\n",
		"f.c":     "#include <s.h>\nint w = SAME(0b1);\n",
		"g.c":     "#include <s.h>\n#if SAME(0b1)\n#endif\nint w;\n",
	})
	for _, tt := range []struct {
		opts       string
		ok, silent bool
	}{
		{"-isystem sys a.c", true, true},
		{"-isystem sys -pedantic a.c", true, true},
		{"-isystem sys -pedantic-errors a.c", true, true},
		{"-isystem sys -pedantic -Werror a.c", true, true},
		{"-I sys a.c", true, true},
		{"-I sys -pedantic a.c", true, false},
		{"-I sys -pedantic-errors a.c", false, false},
		{"-isystem sys b.c", true, true},
		{"-isystem sys -pedantic b.c", true, false},
		{"-isystem sys -pedantic-errors b.c", false, false},
		{"-isystem sys -std=c99 -pedantic-errors c.c", true, true},
		{"-I sys -std=c99 -pedantic-errors c.c", false, false},
		{"-isystem sys -std=c99 -pedantic d.c", true, false},
		{"-isystem sys -std=c99 -pedantic-errors d.c", false, false},
		{"-isystem sys -std=c11 -pedantic-errors d.c", true, true},
		// a binary constant is the file's that has its digits
		{"-isystem sys -pedantic-errors e.c", true, true},
		{"-I sys -pedantic e.c", true, false},
		{"-isystem sys -pedantic f.c", true, false},
		{"-isystem sys -pedantic-errors f.c", false, false},
		{"-isystem sys -pedantic g.c", true, false},
		{"-isystem sys -pedantic-errors g.c", false, false},
	} {
		args := append([]string{"-c", "-o", os.DevNull}, strings.Fields(tt.opts)...)
		for _, cc := range []string{bin, "gcc"} {
			if cc == "gcc" && !checkGcc() {
				continue
			}
			got := runIn(t, dir, cc, args...)
			if (got.status == 0) != tt.ok || (got.stderr == "") != tt.silent {
				t.Errorf("%s %s: status %d, want ok %v and silent %v:\n%s", filepath.Base(cc), tt.opts, got.status, tt.ok, tt.silent, got.stderr)
			}
		}
	}
}

// TestAlignofSpelling: the alignment of an expression is reported with the
// spelling of the operator, of which C23 has two.
func TestAlignofSpelling(t *testing.T) {
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, tt := range []struct{ src, opts, want string }{
		{"int a; int f(void) { return alignof(a); }", "-std=c2x", ""},
		{"int a; int f(void) { return alignof(a); }", "-std=c2x -pedantic", "ISO C does not allow 'alignof (expression)'"},
		{"int a; int f(void) { return alignof a; }", "-std=gnu2x -pedantic-errors", "ISO C does not allow 'alignof (expression)'"},
		{"int a; int f(void) { return _Alignof(a); }", "-std=c2x -pedantic", "ISO C does not allow '_Alignof (expression)'"},
		{"int a; int f(void) { return _Alignof(a); }", "-std=gnu17 -pedantic-errors", "ISO C does not allow '_Alignof (expression)'"},
		{"int a; int f(void) { return alignof(int) + __alignof__(a) + __alignof(a); }", "-std=c2x -pedantic-errors", ""},
	} {
		for _, cc := range compilers {
			got, said := gnuCompile(t, cc, tt.src, strings.Fields(tt.opts))
			want := byte('.')
			switch {
			case tt.want != "" && strings.Contains(tt.opts, "-pedantic-errors"):
				want = 'E'
			case tt.want != "":
				want = 'w'
			}
			if got != want || !strings.Contains(said, tt.want) {
				t.Errorf("%s %s: %s\n\tgot %c, want %c with %q: %s", filepath.Base(cc), tt.opts, tt.src, got, want, tt.want, said)
			}
		}
	}
}

// TestGnuSyntaxProgram: of testdata/oldc/gnu_syntax.c, which TestOldCPrograms
// runs, a pedantic gaston says what gcc says, line by line: gnu_syntax.pedantic
// is gcc's list.
func TestGnuSyntaxProgram(t *testing.T) {
	bin := driverBin(t)
	text, err := os.ReadFile(filepath.Join("testdata", "oldc", "gnu_syntax.pedantic"))
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.TrimSpace(string(text)), "\n")
	slices.Sort(want)
	// said returns the diagnostics as "line: text", sorted, without the
	// severity and what follows the text.
	diagnostic := regexp.MustCompile(`^gnu_syntax\.c:(\d+):(?:\d+:)? (?:warning: |error: )?(.*?)(?: \[.*)?$`)
	said := func(cc string, opts ...string) (int, []string) {
		r := runIn(t, filepath.Join("testdata", "oldc"), cc, append(opts, "-c", "-o", os.DevNull, "gnu_syntax.c")...)
		var lines []string
		for _, line := range strings.Split(r.stderr, "\n") {
			if m := diagnostic.FindStringSubmatch(line); m != nil {
				lines = append(lines, fmt.Sprintf("%s: %s", m[1], m[2]))
			}
		}
		slices.Sort(lines)
		return r.status, lines
	}
	for _, cc := range []string{bin, "gcc"} {
		if cc == "gcc" && !checkGcc() {
			continue
		}
		name := filepath.Base(cc)
		if status, got := said(cc); status != 0 || len(got) > 0 {
			t.Errorf("%s: status %d, said %q", name, status, got)
		}
		if status, got := said(cc, "-pedantic"); status != 0 || !slices.Equal(got, want) {
			t.Errorf("%s -pedantic: status %d, said\n%s\nwant\n%s", name, status, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if status, got := said(cc, "-pedantic-errors"); status == 0 || !slices.Equal(got, want) {
			t.Errorf("%s -pedantic-errors: status %d, said\n%s\nwant\n%s", name, status, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}
