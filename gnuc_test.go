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
	{"-std=gnu89", "-pedantic-errors"},
}

// gnuCases has, for every form, translation units with what the compiler does
// with each in gnuModes: '.' is silence, 'w' a warning and 'E' an error. The
// message is that of the form.
var gnuCases = map[gnuSyntax][]struct{ src, want string }{
	rangeDesignator: {
		{"int a[4] = { [1 ... 2] = 5 };", ".wEEE"},
		{"struct s { int a[4]; } v = { .a[1 ... 2] = 3 };", ".wEEE"},
	},
	rangeCase: {
		{"int f(int x) { switch (x) { case 1 ... 3: return 1; } return 0; }", ".wEEE"},
		{"int f(int x) { switch (x) { case 2 ... 2: return 1; case 'a' ... 'z': return 2; } return 0; }", ".wEEE"},
	},
	omittedOperand: {
		{"int f(int x) { return x ?: 2; }", ".wEEE"},
		{"int f(int x) { return x ? : 2; }", ".wEEE"},
	},
	statementExpr: {
		{"int f(int x) { return ({ int y = x; y + 1; }); }", ".wEEE"},
	},
	labelAddress: {
		{"int f(void) { void *p = &&l; l: return p != 0; }", ".wEEE"},
	},
	computedGoto: {
		{"void f(void *p) { goto *p; }", ".wEEE"},
	},
	emptyBraces: {
		{"int a[2] = { };", ".wE.E"},
		{"struct s { int a; }; int f(void) { struct s v = { }; return v.a; }", ".wE.E"},
		{"struct s { int a; }; int f(void) { return ((struct s) { }).a; }", ".wE.E"},
	},
	fileSemicolon: {
		{"int x;;", ".wEEE"},
		{";", ".wEEE"},
		{"int f(void) { return 0; };", ".wEEE"},
	},
	labelAtEnd: {
		{"void f(void) { goto l; l: }", ".wE.E"},
		{"void f(void) { goto a; a: b: }", ".wE.E"},
		{"void f(int x) { switch (x) { case 1: default: } }", ".wE.E"},
		{"void f(void) { for (;;) { goto l; l: } }", ".wE.E"},
	},
	labelOnDeclaration: {
		{"int f(void) { goto l; l: int x = 1; return x; }", ".wE.E"},
		{"int f(int x) { switch (x) { case 1: int y; y = 2; return y; } return 0; }", ".wE.E"},
		{"int f(void) { goto l; l: typedef int T; return sizeof(T); }", ".wE.E"},
	},
	labelDeclaration: {
		{"void f(void) { __label__ a; goto a; a:; }", ".wEEE"},
		{"int f(int x) { __label__ a, b; __label__ c; if (x) goto a; goto b; a: return 1; b: goto c; c: return ({ __label__ d; goto d; d: 2; }); }", ".wEEE"},
	},
	emptyUnit: {
		{"", ".wEEE"},
		{"/* nothing */", ".wEEE"},
		{"#if 0\nint x;\n#endif", ".wEEE"},
	},
	functionName: {
		{"const char *f(void) { return __FUNCTION__; }", ".wEEE"},
		{"const char *f(void) { return __PRETTY_FUNCTION__; }", ".wEEE"},
	},
	functionNameC90: {
		{"const char *f(void) { return __func__; }", "....E"},
	},
	int128Type: {
		{"__int128 x;", ".wEEE"},
		{"int f(void) { return sizeof(unsigned __int128); }", ".wEEE"},
	},
	zeroSizeArray: {
		{"int a[0];", ".wEEE"},
		{"struct s { int n; int d[0]; };", ".wEEE"},
		{"typedef int T[1 - 1];", ".wEEE"},
		{"int f(int a[0]) { return a != 0; }", ".wEEE"},
	},
	zeroSizeType: {
		{"int f(void) { return sizeof(int[0]); }", ".wEEE"},
	},
	noMembers: {
		{"struct s { };", ".wEEE"},
		{"union u { };", ".wEEE"},
		{"struct s { struct { } e; int a; };", ".wEEE"},
	},
	noNamedMembers: {
		{"struct s { int : 3; };", ".wEEE"},
		{"union u { int : 3; };", ".wEEE"},
	},
	enumForward: {
		{"enum e *p;", ".wEEE"},
		{"enum e; enum e { A };", ".wEEE"},
		{"struct s { enum e *m; };", ".wEEE"},
	},
	wideEnumerator: {
		{"enum e { A = 0x100000000 };", ".wE.E"},
		{"enum e { A = 0x7fffffff, B };", ".wE.E"},
		{"enum e { A = 0x80000000u };", ".wE.E"},
		{"enum e { A = -0x7fffffff - 2L };", ".wE.E"},
	},
	gnuEscape: {
		{`char *s = "\e[0m";`, ".wEEE"},
		{`int c = '\E';`, ".wEEE"},
		{"#if '\\e' == 27\nint x;\n#endif", ".wEEE"},
	},
	mdEscape: {
		{`char *s = "\(";`, ".wEEE"},
		{`char s[] = "\{\[\%";`, ".wEEE"},
		{"#if '\\%' == 37\nint x;\n#endif", ".wEEE"},
	},
}

// gnuQuiet is what none of gnuModes but the last has anything to say of: the
// forms where __extension__ marks them, and ISO C that looks like them. C90
// has neither // nor a declaration after a statement.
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
	check := func(form gnuSyntax, src, want string) {
		t.Helper()
		if len(want) != len(gnuModes) {
			t.Fatalf("%s: %d verdicts for %d modes", src, len(want), len(gnuModes))
		}
		for _, cc := range compilers {
			for i, mode := range gnuModes {
				got, said := gnuCompile(t, cc, src, mode)
				if got != want[i] {
					t.Errorf("%s %v: %s\n\tgot %c, want %c: %s", filepath.Base(cc), mode, src, got, want[i], said)
				}
				if form == nGnuSyntax || want[i] == '.' {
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
		for _, tt := range gnuCases[form] {
			check(form, tt.src, tt.want)
		}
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
// sequences of its strings: they are read where the macro is used.
func TestGnuSyntaxSystemHeader(t *testing.T) {
	bin := driverBin(t)
	header := "struct none { };\nextern int tail[0];\n__int128 wide;\nenum later *forward;;\n" +
		"#define LAST(x) ({ (x) ?: 1; })\n#define NONE { }\n#define ESC \"\\e\"\n" +
		"static inline const char *esc(void) { return \"\\e\"; }\n"
	dir := tree(t, map[string]string{
		"sys/s.h": header,
		"a.c":     "#include <s.h>\nint f(int x) { return LAST(x); }\nint v[2] = NONE;\n",
		"b.c":     "#include <s.h>\nconst char *g(void) { return ESC; }\n",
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
