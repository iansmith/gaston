package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The expected outputs in this file are what gcc 13 -E prints for the same
// input, up to white space.

// ppFiles writes files into a fresh directory, makes it the current directory
// and preprocesses a.c there. It returns the output with each run of white
// space collapsed, and the diagnostics.
func ppFiles(t *testing.T, files map[string]string, includePaths ...string) (out, diags string) {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)

	stderr, err := os.CreateTemp(dir, "stderr")
	if err != nil {
		t.Fatal(err)
	}
	defer stderr.Close()
	saved := os.Stderr
	os.Stderr = stderr
	defer func() { os.Stderr = saved }()
	text, ppErr := newPreprocessorStdInc(includePaths, nil, true).Preprocess(files["a.c"], "a.c")
	stderr.Seek(0, io.SeekStart)
	msgs, err := io.ReadAll(stderr)
	if err != nil {
		t.Fatal(err)
	}
	if ppErr != nil && len(msgs) == 0 {
		t.Errorf("error without a diagnostic: %v", ppErr)
	}
	return strings.Join(strings.Fields(text), " "), string(msgs)
}

// ppCase is one input for ppCases and the output it must give.
type ppCase struct {
	name, src, want string
}

// ppTokens splits preprocessed text into tokens.
func ppTokens(s string) string {
	var toks []string
	for _, word := range strings.Split(s, "\n") {
		for i := 0; i < len(word); {
			if strings.IndexByte(" \t", word[i]) >= 0 {
				i++
				continue
			}
			_, end := scanPPToken(word, i)
			toks = append(toks, word[i:end])
			i = end
		}
	}
	return strings.Join(toks, " ")
}

// ppCases checks that each input gives the tokens of want and no diagnostics.
// With GASTON_CHECK_GCC set it also checks want against the gcc on the PATH.
func ppCases(t *testing.T, cases []ppCase) {
	t.Helper()
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			got, diags := ppFiles(t, map[string]string{"a.c": tt.src})
			if ppTokens(got) != ppTokens(tt.want) || diags != "" {
				t.Errorf("input:\n%s\n got: %s\nwant: %s\ndiagnostics: %s", tt.src, got, tt.want, diags)
			}
			if os.Getenv("GASTON_CHECK_GCC") == "" {
				return
			}
			cmd := exec.Command("gcc", "-E", "-P", "-w", "-")
			cmd.Stdin = strings.NewReader("#line 1 \"a.c\"\n" + tt.src)
			out, err := cmd.Output()
			if err != nil || ppTokens(string(out)) != ppTokens(tt.want) {
				t.Errorf("gcc disagrees with the expectation: %v\n gcc: %s\nwant: %s", err, out, tt.want)
			}
		})
	}
}

// ppError is an input with an error, and the diagnostic it must give.
type ppError struct {
	name, src, want string
}

// ppErrors checks the diagnostics, all of which gcc reports as errors too.
func ppErrors(t *testing.T, cases []ppError) {
	t.Helper()
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if _, diags := ppFiles(t, map[string]string{"a.c": tt.src}); diags != tt.want+"\n" {
				t.Errorf("input:\n%s\n got: %s\nwant: %s", tt.src, diags, tt.want)
			}
			if os.Getenv("GASTON_CHECK_GCC") == "" {
				return
			}
			cmd := exec.Command("gcc", "-E", "-P", "-w", "-")
			cmd.Stdin = strings.NewReader(tt.src)
			if out, err := cmd.CombinedOutput(); err == nil {
				t.Errorf("gcc accepts this:\n%s", out)
			}
		})
	}
}

// TestPPIncludeRecursion: a file may be included while it is being processed;
// only a recursion that no guard ends is an error.
func TestPPIncludeRecursion(t *testing.T) {
	for _, tt := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"self", map[string]string{
			"a.c": "#include \"s.h\"\nend",
			"s.h": "#ifndef S\n#define S\nbefore\n#include \"s.h\"\nafter\n#endif\n",
		}, "before after end"},
		{"mutual", map[string]string{
			"a.c": "#include \"x.h\"\n#include \"y.h\"\nend",
			"x.h": "#ifndef X\n#define X\nx1\n#include \"y.h\"\nx2\n#endif\n",
			"y.h": "#ifndef Y\n#define Y\ny1\n#include \"x.h\"\ny2\n#endif\n",
		}, "x1 y1 y2 x2 end"},
		{"counted", map[string]string{
			"a.c": "#include \"n.h\"\nend",
			"n.h": "#ifndef A\n#define A\n1\n#include \"n.h\"\n#elif !defined B\n#define B\n2\n#include \"n.h\"\n#endif\n",
		}, "1 2 end"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, diags := ppFiles(t, tt.files)
			if got != tt.want || diags != "" {
				t.Errorf("got %q, want %q; diagnostics: %s", got, tt.want, diags)
			}
		})
	}

	// Including itself twice must not take 2^200 steps to fail.
	_, diags := ppFiles(t, map[string]string{
		"a.c": "#include \"r.h\"\n",
		"r.h": "#include \"r.h\"\n#include \"r.h\"\n",
	})
	if diags != "r.h:1: #include nested depth 200 exceeds maximum of 200\n" {
		t.Errorf("unguarded recursion: diagnostics %q", diags)
	}
}

// TestPPLiterals: a macro replaces tokens, never text inside a string literal
// or character constant.
func TestPPLiterals(t *testing.T) {
	ppCases(t, []ppCase{
		{"param in string", "#define M(n) f(\"x\\n n %n\", n)\nM(8)", `f("x\n n %n", 8)`},
		{"param in char", "#define A(a) ((a)-'a' + L'a' + 'n')\nA(c)", `((c)-'a' + L'a' + 'n')`},
		{"macro in string", "#define Q 7\n\"Q\" 'Q' L\"Q\" Q", `"Q" 'Q' L"Q" 7`},
		{"paste in string", "#define P(a) \"a ## b\" a##b\nP(x)", `"a ## b" xb`},
		{"comma and paren in string", "#define M(a,b) b a\nM(\"),(\", ')')", `')' "),("`},
		{"escaped quote", "#define Q 7\n\"\\\"Q\" '\\'' Q", `"\"Q" '\'' 7`},
		{"comment marker in string", "\"/* x */ // y\" /* z */ 1 // w", `"/* x */ // y" 1`},
	})
}

// TestPPStringify: # makes a string of the argument as written (C11 6.10.3.2).
func TestPPStringify(t *testing.T) {
	const defs = "#define s(x) #x\n#define xs(x) s(x)\n#define Q 7\n#define v(x,...) #__VA_ARGS__ #x\n"
	ppCases(t, []ppCase{
		{"not expanded", defs + "s(Q) xs(Q) s(xs(Q))", `"Q" "7" "xs(Q)"`},
		{"string", defs + `s("a\n") s('"') s('\0')`, `"\"a\\n\"" "'\"'" "'\\0'"`},
		{"backslash outside a literal", defs + `s(\n) s(@ \ "a\\b")`, `"\n" "@ \ \"a\\\\b\""`},
		{"white space", defs + "s(  a   +\n\tb/* c */c  )", `"a + b c"`},
		{"no space added", defs + "s(a+b) s(a +b)", `"a+b" "a +b"`},
		{"empty", defs + "s() xs() v(1)", `"" "" "" "1"`},
		{"commas", defs + "v(a , b  ,c \"d,e\") s((a,b))", `"b ,c \"d,e\"" "a" "(a,b)"`},
		{"space before operand", "#define t(x) # x\nt(a)", `"a"`},
		{"object-like", "#define H a # b\n#define HH # ## #\nH HH", `a # b ##`},
		{"C11 example", "#define hash_hash # ## #\n#define mkstr(a) # a\n#define in_between(a) mkstr(a)\n" +
			"#define join(c, d) in_between(c hash_hash d)\njoin(x, y);", `"x ## y";`},
	})
}

// TestPPPaste: ## joins its operands without expanding them (C11 6.10.3.3).
func TestPPPaste(t *testing.T) {
	const defs = "#define C(a,b) a##b\n#define Q 7\n"
	ppCases(t, []ppCase{
		{"not expanded", defs + "C(Q,Q) C(Q,) C(str,Q)", `QQ 7 strQ`},
		{"placemarkers", defs + "C(,) C(a,) C(,b)\n#define T(x,y,z) x ## y ## z\nT(1,,3) T(,,) T(,2,)", `a b 13 2`},
		{"kinds", defs + "C(L,'a') C(L,\"x\") C(+,+) C(1.,e+)5 C(.,5) C(<,<=)", `L'a' L"x" ++ 1.e +5 .5 <<=`},
		{"tokens around", "#define X(a,b) a ## b\nX(1 2, 3 4)", `1 23 4`},
		{"object-like", "#define O a ## b\nO", `ab`},
		{"result is a macro", defs + "#define ab Q\nC(a,b) C(C,)(a,b)", `7 C(a,b)`},
		{"operator from argument", "#define H(x) x\nH(a ## b) H(#)", `a ## b #`},
		{"object and function-like same name", "#define E(x) x##E\n#define x4E ok\nE(x4)", `ok`},
	})
	ppErrors(t, []ppError{
		{"invalid token", "#define C(a,b) a##b\nC(+,a)", `a.c:2: pasting "+" and "a" does not give a valid preprocessing token`},
		{"comment", "#define C(a,b) a##b\nC(/,/)", `a.c:2: pasting "/" and "/" does not give a valid preprocessing token`},
		{"at start", "#define C(a) ## a", `a.c:1: #define C: '##' cannot appear at either end of a macro expansion`},
		{"at end", "#define C a ##", `a.c:1: #define C: '##' cannot appear at either end of a macro expansion`},
		{"stray #", "#define C(a) #b", `a.c:1: #define C: '#' is not followed by a macro parameter`},
	})
}

// TestPPRescan: the result of an expansion is scanned again together with what
// follows, but a macro is not expanded inside its own expansion (C11 6.10.3.4).
func TestPPRescan(t *testing.T) {
	ppCases(t, []ppCase{
		{"C11 example 3", `#define x 3
#define f(a) f(x * (a))
#undef x
#define x 2
#define g f
#define z z[0]
#define h g(~
#define m(a) a(w)
#define w 0,1
#define t(a) a
#define p() int
#define q(x) x
#define r(x,y) x ## y
#define str(x) # x
f(y+1) + f(f(z)) % t(t(g)(0) + t)(1);
g(x+(3,4)-w) | h 5) & m
(f)^m(m);
p() i[q()] = { q(1), r(2,3), r(4,), r(,5), r(,) };
char c[2][6] = { str(hello), str() };`,
			`f(2 * (y+1)) + f(2 * (f(2 * (z[0])))) % f(2 * (0)) + t(1);
f(2 * (2+(3,4)-0,1)) | f(2 * (~ 5)) & f(2 * (0,1))^m(0,1);
int i[] = { 1, 23, 4, 5, };
char c[2][6] = { "hello", "" };`},
		{"mutual", "#define AA BB\n#define BB AA\n#define ID(x) x\nAA BB ID(AA)", `AA BB AA`},
		{"field of the same name", "#define si_pid u.si_pid\n#define S(x) ((x)->si_pid)\nS(p) p->si_pid ((p)->si_pid)",
			`((p)->u.si_pid) p->u.si_pid ((p)->u.si_pid)`},
		{"re-enabled after its end", "#define f(a) a*g\n#define g(a) f(a)\nf(2)(9)", `2*9*g`},
		{"nested in argument", "#define f(x) <x>\nf(f(f(1)))", `< < <1> > >`},
		{"name without call", "#define f(x) <x>\n#define g f\nf g; g(1) f (2) (f)(3)", `f f; <1> <2> (f)(3)`},
		{"call from argument", "#define G0(a) NIL(G1)(a)\n#define G1(a) NIL(a)\n#define NIL(x) x\nG0(42)", `42`},
		{"argument used twice", "#define E strE\n#define D(n) n n #n\n#define strE 1\nD(E)", `1 1 "E"`},
		{"empty operand", "#define EMPTY\n#define foo() bar\n#define ID(x) x\nfoo EMPTY () foo() ID(foo)() ID(foo EMPTY ())", `foo () bar bar bar`},
	})
}

// TestPPSpacing: tokens that expansion puts next to each other stay apart.
func TestPPSpacing(t *testing.T) {
	const defs = "#define ID(x) x\n#define Q -7\n#define EMPTY\n"
	for _, tt := range []struct{ src, want string }{
		{"-Q", "- -7"},
		{"+ID(+)", "+ +"},
		{"ID(a)ID(b)", "a b"},
		{"ID(<)ID(=)", "< ="},
		{".ID(.).", ". . ."},
		{"ID(0xe)+1", "0xe +1"},
		{"ID(L)\"x\"", "L \"x\""},
		{"/ID(/)", "/ /"},
		{"/EMPTY*", "/ *"},
		{"0xe+1", "0xe+1"},
	} {
		if got, diags := ppFiles(t, map[string]string{"a.c": defs + tt.src}); got != tt.want || diags != "" {
			t.Errorf("%s: got %q, want %q; diagnostics: %s", tt.src, got, tt.want, diags)
		}
	}
}

// TestPPVariadic: __VA_ARGS__, and GCC's named variable arguments and comma
// deletion.
func TestPPVariadic(t *testing.T) {
	ppCases(t, []ppCase{
		{"empty", "#define V(...) [__VA_ARGS__|#__VA_ARGS__]\nV() V( ) V(,) V(a,) V( a , b )",
			`[|""] [|""] [,|","] [a,|"a,"] [a , b|"a , b"]`},
		{"missing", "#define L(f,...) p(f,__VA_ARGS__)\nL(1) L(1,) L(1,2,3)", `p(1,) p(1,) p(1,2,3)`},
		{"comma deletion", "#define Q 7\n#define L(f,...) p(f, ## __VA_ARGS__)\nL(1) L(1,) L(1,2,Q) L(Q,Q)",
			`p(1) p(1,) p(1,2,7) p(7,7)`},
		{"only parameter", "#define L(...) p(0, ## __VA_ARGS__)\nL() L(1) L(,)", `p(0) p(0,1) p(0,,)`},
		{"named", "#define L(f, a...) p(f, ## a) #a\nL(1) L(1,2,3)", `p(1) "" p(1,2,3) "2,3"`},
		{"counting", "#define N(...) N_(__VA_ARGS__,3,2,1,0,)\n#define N_(a,b,c,n,...) n\nN(x) N(x,y) N(x,y,z)", `1 2 3`},
	})
}

// TestPPArguments: argument lists may span lines and directives.
func TestPPArguments(t *testing.T) {
	const defs = "#define F(a,b) <a|b>\n#define G() g\n"
	ppCases(t, []ppCase{
		{"empty", defs + "F(,) G() G( ) F((a,b),[c) F({,})", `<|> g g <(a,b)|[c> <{|}>`},
		{"lines", defs + "F\n(\n1\n,2)\nx", `<1|2> x`},
		{"comments", defs + "F(1 // ,)\n,/* ( */ 2)", `<1|2>`},
		{"directive inside", defs + "F(1,\n#ifdef F\n2\n#else\n3\n#endif\n)", `<1|2>`},
		{"directive after name", defs + "F\n#undef F\n(1,2)", `F (1,2)`},
		{"open parenthesis outside a call", "#define A 1\nf(A,\n#undef A\nA)", `f(1, A)`},
		{"apostrophe in skipped text", "#if 0\ndon't /* \n#endif\n1", `1`},
	})
	ppErrors(t, []ppError{
		{"too many", "#define F(a) a\nF(1,2)", `a.c:2: macro "F" passed 2 arguments, but takes just 1`},
		{"too few", "#define F(a,b) a\nF(1)", `a.c:2: macro "F" requires 2 arguments, but only 1 given`},
		{"unterminated", "#define F(a) a\n\nF(1", `a.c:3: unterminated argument list invoking macro "F"`},
	})
}

// TestPPLine: __LINE__ is the line of the token, or of the macro name whose
// expansion has it.
func TestPPLine(t *testing.T) {
	ppCases(t, []ppCase{
		{"in call", "f(1,\n__LINE__,\n__LINE__)", `f(1, 2, 3)`},
		{"in macro call", "#define M(a,b) a b __LINE__\nM(__LINE__,\n__LINE__) __LINE__", `2 3 2 3`},
		{"nested", "#define L __LINE__\n#define ID(x) x\nID(\nL\nID(\nL)) L", `4 6 6`},
		{"splice and comment", "a \\\n__LINE__ /*\n*/ __LINE__\n__LINE__", `a 2 3 4`},
	})
}

// TestPPOutputLines: every token keeps its source line in the output.
func TestPPOutputLines(t *testing.T) {
	src := "#define F(a,b) a b\n/* c\nc */ one /*\n*/ two \\\nthree\nF(1,\n2) four\n\nfive\n"
	out, err := newPreprocessor(nil, nil).Preprocess(src, "a.c")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"", "", "one", "two", "three", "1", "2 four", "", "five", ""}
	got := strings.Split(out, "\n")
	for i := range got {
		got[i] = strings.TrimSpace(got[i])
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got lines %q, want %q", got, want)
	}
}

// TestPPIfExpressions: #if computes with 64-bit integers of either signedness.
func TestPPIfExpressions(t *testing.T) {
	trueExprs := []string{
		"-1 > 0u", "(1 ? -1 : 0u) > 0", "(0u && 1) - 1 < 0", "(1u == 1) - 2 < 0", "!(1u - 2 < 0)",
		"~0u == 0xffffffffffffffff", "0xffffffffffffffffu + 1 == 0", "-1/2u > 5",
		"18446744073709551615 > 0", "9223372036854775808 > 0", "01777777777777777777777 > 0",
		"-9223372036854775807-1 < 0", "(-9223372036854775807-1) / -1 < 0", "(-9223372036854775807-1) % -1 == 0",
		"-7 % 3 == -1", "-7 / 2 == -3", "-1 >> 63 == -1", "-1 >> 100 == -1", "1 << 64 == 0", "4 >> -1 == 8",
		"2 - 3 - 4 == -5", "(1 | 2 ^ 3 & 4) == 3", "-1 < 0 == 1", "!0 + 1 == 2", "- - 1", "~-1 == 0", "(1, 0) == 0",
		"1 || 1/0", "!(0 && 1%0)", "(0 ? 1/0 : 2) == 2", "(1 ? 2 : 1/0) == 2", "0 ? 1 : 0 ? 0 : 1",
		"0b101 == 5", "010 == 8", "0XfFuL == 255", "1LLu", "1llU",
		"'a' == 97", "'\\377' == 255", "'\\x41' == 65", "'\\0' == 0", "'\\12' == 10", "'\\\\' == 92", "'\\'' == 39", "'\\e' == 27",
		"'ab' == 24930", "'\\377aaa' < 0", "L'\\377' == 255", "L'é' == 233", "L'\\0'-1 > 0",
		"!X", "!int", "!defined X", "!defined(X)", "defined D", "defined ( D ) && D == 0", "defined F && !F",
		"I", "defined __has_include", "defined __LINE__", "__LINE__ == 5", "!__has_attribute(X)", "__has_include(\"a.c\")",
		"!__has_include(<none/a.h>)", "__has_include(H)", "!__has_include(<none//a.h>)",
	}
	const defs = "#define D 0\n#define F(x) x\n#define I defined D\n#define H \"a.c\"\n"
	for _, expr := range trueExprs {
		src := defs + "#if " + expr + "\nyes\n#else\nno\n#endif"
		got, diags := ppFiles(t, map[string]string{"a.c": src})
		if got != "yes" || diags != "" {
			t.Errorf("#if %s: got %q, want yes; diagnostics: %s", expr, got, diags)
		}
		if os.Getenv("GASTON_CHECK_GCC") != "" {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "a.c"), []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("gcc", "-E", "-P", "-w", "a.c")
			cmd.Dir = dir
			if out, err := cmd.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "yes" {
				t.Errorf("#if %s: gcc disagrees: %v %s", expr, err, out)
			}
		}
	}

	var bad []ppError
	for _, tt := range [][2]string{
		{"", "#if with no expression"},
		{"1/0", "#if: division by zero"},
		{"1 2", `#if: missing binary operator before token "2"`},
		{"0 && a b", `#if: missing binary operator before token "b"`},
		{"f(1)", `#if: missing binary operator before token "("`},
		{"(1", "#if: missing ')' in expression"},
		{"(1 2)", `#if: missing binary operator before token "2"`},
		{"1)", "#if: missing '(' in expression"},
		{"()", "#if: missing expression between '(' and ')'"},
		{"1 +", "#if: operator '+' has no right operand"},
		{"!", "#if: operator '!' has no right operand"},
		{"1 ? 2", "#if: '?' without following ':'"},
		{"1 ?: 2", "#if: operator '?' has no right operand"},
		{"1 : 2", "#if: ':' without preceding '?'"},
		{"1.0", "#if: floating constant 1.0 in preprocessor expression"},
		{"1e3", "#if: floating constant 1e3 in preprocessor expression"},
		{"08", `#if: invalid digit "8" in constant 08`},
		{"1x", `#if: invalid suffix "x" on integer constant`},
		{"1lul", `#if: invalid suffix "lul" on integer constant`},
		{`"a"`, `#if: token "\"a\"" is not valid in preprocessor expressions`},
		{"1 = 1", `#if: token "=" is not valid in preprocessor expressions`},
		{"''", "#if: empty character constant"},
		{"defined", `#if: operator "defined" requires an identifier`},
		{"defined(X", `#if: missing ')' after "defined"`},
		{"__has_attribute", `#if: missing '(' after "__has_attribute"`},
	} {
		bad = append(bad, ppError{tt[0], "#if " + tt[0] + "\n#endif", "a.c:1: " + tt[1]})
	}
	ppErrors(t, bad)
}
