package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
		// gcc warns of a constant of several characters: TestMultiCharConstants.
		wantDiags := ""
		if expr == "'ab' == 24930" || expr == "'\\377aaa' < 0" {
			wantDiags = "a.c:5: warning: multi-character character constant"
		}
		// And of a decimal constant that only an unsigned type holds: TestConstantTooLarge.
		if expr == "18446744073709551615 > 0" || expr == "9223372036854775808 > 0" {
			wantDiags = "a.c:5: warning: integer constant is so large that it is unsigned"
		}
		if got != "yes" || strings.TrimSpace(diags) != wantDiags {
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

// TestPPConditionals covers the directives that select groups.
func TestPPConditionals(t *testing.T) {
	ppCases(t, []ppCase{
		{"elif_after_taken", "#if 1\na\n#elif 1/0\nb\n#elif 1\nc\n#else\nd\n#endif\n", "a"},
		{"elif_chain", "#if 0\na\n#elif 0\nb\n#elif 1\nc\n#else\nd\n#endif\n", "c"},
		{"elifdef", "#define X\n#ifdef Y\na\n#elifdef X\nb\n#endif\n#ifdef Y\nc\n#elifndef Y\nd\n#endif\n", "b d"},
		{"skipped_nested", "#if 0\n#if 1\na\n#else\nb\n#endif\n#elif 1\nc\n#endif\n", "c"},
		{"skipped_garbage", "#if 0\n#foo\n#if 1/0\n#ifdef\n#endif\n#endif\n#define\n#include\nit's\n#error no\n#line x\n#endif\nend\n", "end"},
		{"null_directive", "#\n# /* nothing */\n#//\na\n", "a"},
		{"continued", "#def\\\nine A \\\n  1 \\\n  2\nA\n#if \\\n 1\nb\n#endif\n", "1 2 b"},
		{"empty_first_line", "#define F(x) \\\n\\\n  x + \\\n  x\nF(1)\n", "1 + 1"},
		{"comments", "/* a\n*/ # /* b */ define /* c\n */ A /* d */ 1 // e\nA\n", "1"},
		{"comment_spans_directive", "#define A 1 /* x\n#define A 2\n*/ + 3\nA\n", "1 + 3"},
		// extra_tokens: gcc warns about them, so the case is in TestEndifLabels
		// and TestExtraTokens, with its warnings.
		{"digraph_hash", "%:define A(x) %:x %:%: _y\n", ""},
		{"from_macro", "#define H # define X 1\nH\nX\n", "# define X 1 X"},
	})
	ppErrors(t, []ppError{
		{"unterminated", "\n#if 1\n#ifdef A\n#else\n", "a.c:3: unterminated #ifdef\na.c:2: unterminated #if"},
		{"else_twice", "#if 0\n#else\n#else\n#endif\n", "a.c:3: #else after #else"},
		{"elif_after_else", "#if 0\n#else\n#elif 1\n#endif\n", "a.c:3: #elif after #else"},
		{"stray_else", "#else\n", "a.c:1: #else without #if"},
		{"stray_elif", "#elif 1\n", "a.c:1: #elif without #if"},
		{"stray_endif", "#endif\n", "a.c:1: #endif without #if"},
		{"unknown", "#foo bar\n", "a.c:1: invalid preprocessing directive #foo"},
		{"not_a_name", "# !\n", "a.c:1: invalid preprocessing directive #!"},
		{"ifdef_nothing", "#ifdef\n#endif\n", "a.c:1: no macro name given in #ifdef directive"},
		{"ifdef_number", "#ifdef 3\n#endif\n", "a.c:1: #ifdef: macro names must be identifiers"},
		{"undef_nothing", "#undef\n", "a.c:1: no macro name given in #undef directive"},
		{"define_defined", "#define defined 1\n", "a.c:1: #define: cannot use \"defined\" as a macro name"},
		{"error", "#error  stop /* c */ here\n", "a.c:1: #error stop here"},
	})
}

// TestPPLineDirective covers #line and line markers.
func TestPPLineDirective(t *testing.T) {
	ppCases(t, []ppCase{
		{"number", "#line 100\n__LINE__\n\n__LINE__ __FILE__\n", `100 102 "a.c"`},
		{"file", "#line 7 \"d\\\\x \\\"y\\\".c\"\n__LINE__ __FILE__\n", `7 "d\\x \"y\".c"`},
		{"expanded", "#define N 012\n#define F \"m.c\"\n#line N F\n__LINE__ __FILE__\n", `12 "m.c"`},
		{"marker", "# 33 \"g.c\" 1 3\n__LINE__ __FILE__\n", `33 "g.c"`},
		{"base_file", "#line 3 \"g.c\"\n__FILE__ __INCLUDE_LEVEL__\n", `"g.c" 0`},
	})
	ppErrors(t, []ppError{
		{"no_number", "#line \"f\"\n", "a.c:1: \"\\\"f\\\"\" after #line is not a positive integer"},
		{"suffix", "#line 12L\n", "a.c:1: \"12L\" after #line is not a positive integer"},
		{"name", "#line 12 f\n", "a.c:1: invalid filename \"f\" in line directive"},
		{"empty", "#line\n", "a.c:1: unexpected end of file after #line"},
		{"sets_diagnostics", "#line 40 \"g.y\"\n#error x\n", "g.y:40: #error x"},
	})
}

// TestPPPredefined covers the predefined macros whose value changes.
func TestPPPredefined(t *testing.T) {
	ppCases(t, []ppCase{
		{"counter", "#define J(a,b) a##b\n#define K(a,b) J(a,b)\n__COUNTER__ K(x,__COUNTER__)\n#if __COUNTER__ == 2\n__COUNTER__\n#endif\n", "0 x1 3"},
		{"counter_argument_once", "#define TWO(x) x x\nTWO(__COUNTER__) __COUNTER__\n", "0 0 1"},
		{"defined", "#if defined __COUNTER__ && defined __FILE__ && defined __DATE__ && defined __INCLUDE_LEVEL__\nyes\n#endif\n", "yes"},
	})
}

// TestPPStandard covers what -std= changes.
func TestPPStandard(t *testing.T) {
	defer func() { cStd = gnu17 }()
	const src = `#define SHOW(x) SHOW1(x)
#define SHOW1(x) #x
#define CALL(...) f(0, ##__VA_ARGS__)
SHOW(__STDC_VERSION__) SHOW(__STRICT_ANSI__) SHOW(__STDC_UTF_16__) SHOW(linux) SHOW(unix) CALL() CALL(1) "??="
`
	for _, tt := range []struct{ std, want string }{
		{"c89", `"__STDC_VERSION__" "1" "__STDC_UTF_16__" "linux" "unix" f(0,) f(0,1) "#"`},
		{"gnu90", `"__STDC_VERSION__" "__STRICT_ANSI__" "__STDC_UTF_16__" "1" "1" f(0) f(0,1) "??="`},
		{"iso9899:199409", `"199409L" "1" "__STDC_UTF_16__" "linux" "unix" f(0,) f(0,1) "#"`},
		{"c99", `"199901L" "1" "__STDC_UTF_16__" "linux" "unix" f(0,) f(0,1) "#"`},
		{"gnu99", `"199901L" "__STRICT_ANSI__" "1" "1" "1" f(0) f(0,1) "??="`},
		{"c11", `"201112L" "1" "1" "linux" "unix" f(0,) f(0,1) "#"`},
		{"iso9899:2011", `"201112L" "1" "1" "linux" "unix" f(0,) f(0,1) "#"`},
		{"gnu11", `"201112L" "__STRICT_ANSI__" "1" "1" "1" f(0) f(0,1) "??="`},
		{"c17", `"201710L" "1" "1" "linux" "unix" f(0,) f(0,1) "#"`},
		{"gnu18", `"201710L" "__STRICT_ANSI__" "1" "1" "1" f(0) f(0,1) "??="`},
		{"gnu2x", `"202000L" "__STRICT_ANSI__" "1" "1" "1" f(0) f(0,1) "??="`},
	} {
		std, err := parseCStandard(tt.std)
		if err != nil {
			t.Error(err)
			continue
		}
		cStd = std
		got, diags := ppFiles(t, map[string]string{"a.c": src})
		// GNU C leaves the trigraph alone, and gcc says so: see TestTrigraphs.
		wantDiags := ""
		if strings.HasPrefix(tt.std, "gnu") {
			wantDiags = "a.c:4: warning: trigraph ??= ignored, use -trigraphs to enable"
		}
		if ppTokens(got) != ppTokens(tt.want) || strings.TrimSpace(diags) != wantDiags {
			t.Errorf("-std=%s\n got: %s\nwant: %s\ndiagnostics: %s", tt.std, got, tt.want, diags)
		}
		if os.Getenv("GASTON_CHECK_GCC") != "" {
			out, err := gccPreprocess(src, nil, "-std="+tt.std, "-")
			if err != nil || ppTokens(out) != ppTokens(tt.want) {
				t.Errorf("gcc -std=%s disagrees with the expectation: %v\n gcc: %s\nwant: %s", tt.std, err, out, tt.want)
			}
		}
	}
	for _, name := range []string{"", "c", "99", "gnu", "c12", "gnu++17", "iso9899:99", "gnuc99"} {
		if _, err := parseCStandard(name); err == nil {
			t.Errorf("-std=%s was accepted", name)
		}
	}
	// A macro of the command line stays, also one that the mode removes.
	cStd, _ = parseCStandard("c99")
	out, err := newPreprocessorStdInc(nil, []string{"linux=7"}, true).Preprocess("linux\n", "a.c")
	if err != nil || strings.TrimSpace(out) != "7" {
		t.Errorf("-std=c99 -Dlinux=7: got %q, %v", out, err)
	}
}

// TestPPDumpMacros checks what -dM prints.
func TestPPDumpMacros(t *testing.T) {
	const src = `#define ZA(x,...) #x __VA_ARGS__ ## y
#define ZB( a... ) f( a )
#define ZC
#define ZD() - /* c */ 1
#define ZE (x)
#define ZF 1
#define ZG 1
#undef ZF
`
	const want = `#define ZA(x,...) #x __VA_ARGS__ ## y
#define ZB(a...) f( a )
#define ZC 
#define ZD() - 1
#define ZE (x)
#define ZG 1
`
	pick := func(text string) string {
		var out []string
		for line := range strings.Lines(text) {
			if strings.HasPrefix(line, "#define Z") {
				out = append(out, line)
			}
		}
		slices.Sort(out)
		return strings.Join(out, "")
	}
	pp := newPreprocessorStdInc(nil, nil, true)
	if _, err := pp.Preprocess(src, "a.c"); err != nil {
		t.Fatal(err)
	}
	dump := pp.dumpMacros()
	if got := pick(dump); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if !strings.Contains(dump, "#define __STDC_VERSION__ 201710L\n") || strings.Contains(dump, "__LINE__") {
		t.Errorf("want __STDC_VERSION__ and no __LINE__ in:\n%s", dump)
	}
	if os.Getenv("GASTON_CHECK_GCC") != "" {
		if out, err := gccPreprocess(src, nil, "-dM", "-"); err != nil || pick(out) != want {
			t.Errorf("gcc disagrees with the expectation: %v\n%s", err, pick(out))
		}
	}
	// The dump defines the same macros again.
	again := &preprocessor{defines: make(map[string]*macroDef)}
	if _, err := again.Preprocess(dump, "dump.h"); err != nil || again.dumpMacros() != dump {
		t.Errorf("the dump does not reproduce itself: %v", err)
	}
}

// TestPPDate checks the format of __DATE__ and __TIME__, with the time that
// SOURCE_DATE_EPOCH fixes.
func TestPPDate(t *testing.T) {
	t.Setenv("SOURCE_DATE_EPOCH", "86461")
	out, err := newPreprocessorStdInc(nil, nil, true).Preprocess("__DATE__ __TIME__\n", "a.c")
	if want := `"Jan  2 1970" "00:01:01"` + "\n"; err != nil || out != want {
		t.Errorf("got %q, %v, want %q", out, err, want)
	}
}

// TestPPPragma covers the pragmas that the preprocessor executes.
func TestPPPragma(t *testing.T) {
	ppCases(t, []ppCase{
		{"push_pop", "#define X 1\n#pragma push_macro(\"X\")\n#undef X\n#define X 2\nX\n#pragma pop_macro(\"X\")\nX\n", "2 1"},
		{"push_undefined", "#pragma push_macro(\"X\")\n#define X 2\nX\n#pragma pop_macro(\"X\")\nX\n", "2 X"},
		{"push_twice", "#define X 1\n#pragma push_macro(\"X\")\n#pragma push_macro(\"X\")\n#undef X\n#pragma pop_macro(\"X\")\nX\n#undef X\n#pragma pop_macro(\"X\")\nX\n#undef X\n#pragma pop_macro(\"X\")\nX\n", "1 1 X"},
		{"operator", "#define X 1\n#define PUSH _Pragma(\"push_macro(\\\"X\\\")\")\n#define POP _Pragma(\"pop_macro(\\\"X\\\")\")\nPUSH\n#undef X\nX\nPOP X\n", "X 1"},
	})
	ppErrors(t, []ppError{
		{"operator_syntax", "_Pragma(once)\n", "a.c:1: _Pragma takes a parenthesized string literal"},
		{"error", "#pragma GCC error \"stop\"\n", "a.c:1: stop"}, // gcc: "error: stop"
	})
	// gcc implements this one; without it the program would mean something
	// else. (#pragma pack is implemented: pragmapack.go.)
	for _, name := range []string{"scalar_storage_order"} {
		_, diags := ppFiles(t, map[string]string{"a.c": "#pragma " + name + " x\n"})
		if want := "a.c:1: #pragma " + name + " is not supported\n"; diags != want {
			t.Errorf("#pragma %s:\n got: %s\nwant: %s", name, diags, want)
		}
	}
	// These go on to the compiler, checked (pragmasym.go).
	for _, tt := range []struct{ src, out, diags string }{
		{"#pragma weak x\n", "#pragma weak(x)", ""},
		{"#pragma weak x = y\n", "#pragma weak(x=y)", ""},
		{"#define N n\n#pragma redefine_extname x N\n", "#pragma redefine_extname(x,n)", ""},
		{"#pragma redefine_extname x\n", "", "a.c:1: warning: malformed '#pragma redefine_extname', ignored\n"},
	} {
		out, diags := ppFiles(t, map[string]string{"a.c": tt.src})
		if strings.TrimSpace(out) != tt.out || diags != tt.diags {
			t.Errorf("%s:\n got: %q, %q\nwant: %q, %q", tt.src, out, diags, tt.out, tt.diags)
		}
	}
	_, diags := ppFiles(t, map[string]string{"a.c": "#warning careful\n#pragma GCC diagnostic push\n"})
	want := "a.c:1: warning: #warning careful\n"
	if diags != want {
		t.Errorf("warnings:\n got: %s\nwant: %s", diags, want)
	}
}

// TestPPIncludeForms covers how #include finds its file.
func TestPPIncludeForms(t *testing.T) {
	for _, tt := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"macro_operand", map[string]string{
			"a.c":    "#define Q \"q.h\"\n#define S(x) <x.h>\n#define STR(x) #x\n#define X(x) STR(x)\n#include Q\n#include S(s)\n#include X(q.h)\n",
			"q.h":    "q",
			"i1/s.h": "s",
			"i1/q.h": "wrong",
		}, "q s q"},
		{"file_name_not_cleaned", map[string]string{
			"a.c":    "#include \"d/../d/x.h\"\n#include <y.h>\n",
			"d/x.h":  "__FILE__ __BASE_FILE__ __INCLUDE_LEVEL__\n#include \"../d/z.h\"\n",
			"d/z.h":  "__FILE__ __INCLUDE_LEVEL__\n",
			"i1/y.h": "__FILE__",
		}, `"d/../d/x.h" "a.c" 1 "d/../d/../d/z.h" 2 "i1/y.h"`},
		{"next", map[string]string{
			"a.c":    "#include <x.h>\n#include \"d/x.h\"\n#include_next <x.h>\n",
			"i1/x.h": "one\n#if __has_include_next(<x.h>)\n#include_next <x.h>\n#endif\n",
			"i2/x.h": "two\n",
			"d/x.h":  "d\n#include_next <x.h>\n",
		}, "one two d one two one two"},
		{"directory_is_not_a_file", map[string]string{
			"a.c": "#include <x.h>\n#include \"x.h\"\n#if __has_include(<i1>)\nbad\n#endif\n", "i1/x.h/y": "bad", "i2/x.h": "two",
		}, "two two"},
		{"once", map[string]string{
			"a.c": "#include \"x.h\"\n#include \"./x.h\"\n#include <x.h>\n#include \"y.h\"\n#include \"y.h\"\n",
			"x.h": "#pragma once\nx\n", "i1/x.h": "_Pragma(\"once\") one\n", "y.h": "y\n",
		}, "x one y y"},
		{"import", map[string]string{"a.c": "#import \"x.h\"\n#import \"x.h\"\n#include \"x.h\"\n", "x.h": "x\n"}, "x"},
		{"line_does_not_move_the_file", map[string]string{
			"a.c": "#line 1 \"else/where.c\"\n#include \"x.h\"\n__LINE__ __FILE__\n", "x.h": "x\n",
		}, `x 2 "else/where.c"`},
		{"pragma_push_across_files", map[string]string{
			"a.c": "#define X 1\n#include \"p.h\"\nX\n", "p.h": "#pragma push_macro(\"X\")\n#undef X\n#define X 2\nX\n#pragma pop_macro(\"X\")\n",
		}, "2 1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, diags := ppFiles(t, tt.files, "i1", "i2")
			// gcc 13 warns of the two forms that are GNU C's, see TestIncludeForms.
			wantDiags := map[string]string{
				"next":   "a.c:3: warning: #include_next in primary source file",
				"import": "a.c:1: warning: #import is a deprecated GCC extension\na.c:2: warning: #import is a deprecated GCC extension",
			}[tt.name]
			if ppTokens(got) != ppTokens(tt.want) || strings.TrimSpace(diags) != wantDiags {
				t.Errorf("got: %s\nwant: %s\ndiagnostics: %s", got, tt.want, diags)
			}
			if os.Getenv("GASTON_CHECK_GCC") == "" {
				return
			}
			dir := t.TempDir()
			for name, text := range tt.files {
				path := filepath.Join(dir, name)
				os.MkdirAll(filepath.Dir(path), 0o755)
				os.WriteFile(path, []byte(text), 0o644)
			}
			cmd := exec.Command("gcc", "-E", "-P", "-w", "-nostdinc", "-Ii1", "-Ii2", "a.c")
			cmd.Dir = dir
			out, err := cmd.Output()
			if err != nil || ppTokens(string(out)) != ppTokens(tt.want) {
				t.Errorf("gcc disagrees with the expectation: %v\n gcc: %s\nwant: %s", err, out, tt.want)
			}
		})
	}
	_, diags := ppFiles(t, map[string]string{"a.c": "#include \"\"\n#include <x\n#include x\n#include \"no.h\"\n#if __has_include(x)\n#endif\n"})
	want := `a.c:1: #include: empty filename
a.c:2: #include: missing terminating > character
a.c:3: #include: expected "FILENAME" or <FILENAME>, found "x"
a.c:4: #include "no.h": file not found
a.c:5: #if: operator "__has_include": expected "FILENAME" or <FILENAME>, found "x"
`
	if diags != want {
		t.Errorf("diagnostics:\n got: %s\nwant: %s", diags, want)
	}
}

// TestPPRun compiles and runs a program that depends on the preprocessor.
func TestPPRun(t *testing.T) {
	requireProgRunner(t)
	runTestdata(t, buildLibgastonc(t), "pp_macros")
}

// TestPPDiagnosticLines checks that errors in the preprocessed program name the
// line of the source: after an #include, inside one, and as #line says. The
// markers that tell the lexer may stand between any two tokens.
func TestPPDiagnosticLines(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "gaston")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	for name, text := range map[string]string{
		"good.h":  "int a;\nint b;\n",
		"bad.h":   "int c;\nint d = ;\n",
		"items.h": "one,\ntwo\n",
		"size.h":  "(16)\n",
		"body.h":  "{ int x; }\n",
		"text.h":  "\"b\"\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, tt := range []struct{ name, src, want string }{
		{"after_include", "#include \"good.h\"\nint e = ;\n", "a.c:2: "},
		{"in_include", "int e;\n#include \"bad.h\"\n", "bad.h:2: "},
		{"semantic", "#include \"good.h\"\nint e = undefd;\n", "a.c:2: "},
		{"line_directive", "#line 40 \"scan.l\"\nint e;\nint f = ;\n", "scan.l:41: "},
		{"between_tokens", `enum {
#include "items.h"
};
_Alignas
#include "size.h"
int e;
struct s
#include "body.h"
s = { 1 };
struct
#line 20
__attribute__((packed))
#line 30
p { char c; int i; };
_Static_assert(sizeof(struct p) == 5, "packed");
char text[] = "a"
#include "text.h"
"c";
_Static_assert(sizeof text == 4, "text");
int f = ;
`, "a.c:36: "},
	} {
		src := filepath.Join(dir, "a.c")
		if err := os.WriteFile(src, []byte(tt.src), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(bin, "-c", "-o", "a.o", "a.c")
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.HasPrefix(string(out), tt.want) {
			t.Errorf("%s: want one error at %s\ngot: %v\n%s", tt.name, tt.want, err, out)
		}
		if os.Getenv("GASTON_CHECK_GCC") != "" {
			cmd := exec.Command("gcc", "-w", "-fsyntax-only", "a.c")
			cmd.Dir = dir
			if out, _ := cmd.CombinedOutput(); !strings.Contains("\n"+string(out), "\n"+strings.TrimSpace(tt.want)) {
				t.Errorf("%s: gcc disagrees with the line %s\n%s", tt.name, tt.want, out)
			}
		}
	}
}
