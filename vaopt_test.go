package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestVaOpt: __VA_OPT__ in the replacement list of a variadic macro, which
// gaston refused. What each call expands to is gcc 13's, which has it in
// every mode; GASTON_CHECK_GCC=1 asks gcc again.
func TestVaOpt(t *testing.T) {
	const defs = "#define EMPTY\n#define ID(x) x\n"
	cases := []struct{ def, calls, want string }{
		// The comma only when something follows it. The variable arguments
		// are none when their expansion has no token.
		{"#define F(a, ...) f(a __VA_OPT__(,) __VA_ARGS__)", "F(1) | F(1,) | F(1, 2) | F(1, 2, 3) | F() | F(,) | F(1, EMPTY) | F(1, ID()) | F(1, ID(2))",
			"f(1 ) | f(1 ) | f(1 , 2) | f(1 , 2, 3) | f( ) | f( ) | f(1 ) | f(1 ) | f(1 , 2)"},
		{"#define G(X, ...) X __VA_OPT__(= { __VA_ARGS__ })", "G(x) | G(x, 1, 2) | G(x, EMPTY EMPTY)", "x | x = { 1, 2 } | x"},
		{"#define L(fmt, ...) printf(fmt __VA_OPT__(,) __VA_ARGS__)", `L("a") | L("a", 1, 2) | L("a", )`, `printf("a" ) | printf("a" , 1, 2) | printf("a" )`},
		{"#define C(...) __VA_OPT__(a, b) , __VA_OPT__((c))", "C() | C(1)", ", | a, b , (c)"},
		{"#define M(a, b, ...) a __VA_OPT__(b) __VA_OPT__(b b) __VA_ARGS__", "M(1, 2) | M(1, 2, 3) | M(1, 2, ) | M(1, , 3)", "1 | 1 2 2 2 3 | 1 | 1 3"},
		{"#define E(...) [__VA_OPT__()] [ __VA_OPT__( ) ] [__VA_OPT__(  a  )]", "E() | E(1)", "[] [ ] [] | [] [ ] [a]"},
		{"#define P(...) __VA_OPT__ (a (b) c) __VA_OPT__(d)) (__VA_OPT__(e)", "P() | P(1)", ") ( | a (b) c d) (e"},
		// Parameters in it are replaced, and expanded unless # or ## has them.
		{"#define N(x, ...) __VA_OPT__(ID(x) ID(__VA_ARGS__))", "N(1) | N(1, 2) | N(EMPTY, ID(3))", "| 1 2 | 3"},
		{"#define Q(x, ...) __VA_OPT__(#x #__VA_ARGS__ x) end", "Q(a b) | Q(a b, c d , e) | Q(EMPTY, EMPTY) | Q(EMPTY, x)", `end | "a b" "c d , e" a b end | end | "EMPTY" "x" end`},
		{"#define H(...) __VA_OPT__(a ## __VA_ARGS__ ## b)", "H() | H(1) | H(1, 2) | H(EMPTY)", "| a1b | a1, 2b |"},
		{"#define T(...) __VA_OPT__(# __VA_ARGS__) | __VA_OPT__(a ## __VA_ARGS__)", `T() ; T(1 , "x") ; T(EMPTY)`, `| ; "1 , \"x\"" | a1 , "x" ; |`},
		// One operand for a ## outside it.
		{"#define P1(x, ...) x ## __VA_OPT__(y z) ## w", "P1(a) | P1(a, 1) | P1(, 1) | P1()", "aw | ay zw | y zw | w"},
		{"#define P2(x, ...) __VA_OPT__(x ## x) ## y", "P2(a) | P2(a, 1) | P2(, 1)", "y | aay | y"},
		{"#define P3(x, ...) a ## __VA_OPT__() ## b", "P3(a) | P3(a, 1)", "ab | ab"},
		{"#define P4(x, ...) x ## __VA_OPT__(x) c", "P4(a) | P4(a, 1) | P4(, 1)", "a c | aa c | c"},
		{"#define P5(x, ...) x ## __VA_OPT__(__VA_ARGS__) ## x", "P5(a) | P5(a, b) | P5(a, b c) | P5(a, EMPTY)", "aa | aba | ab ca | aa"},
		{"#define P6(x, ...) __VA_OPT__(x) ## __VA_OPT__(x)", "P6(a) | P6(a, 1) | P6(, 1)", "| aa |"},
		// The string of what it became.
		{"#define S(...) #__VA_OPT__(x ## x __VA_ARGS__)", `S() | S(1) | S(a  b , c) | S(EMPTY) | S("q\n")`, `"" | "xx 1" | "xx a b , c" | "" | "xx \"q\\n\""`},
		{"#define SS(x, ...) #__VA_OPT__(x) #__VA_OPT__() # __VA_OPT__( x   y )", "SS(a) | SS(a, 1) | SS(ID(a), 1)", `"" "" "" | "a" "" "a y" | "a" "" "a y"`},
		// In the macros it calls, and with GNU C's named variable parameter.
		{"#define FE(...) __VA_OPT__(__VA_ARGS__ FE2(__VA_ARGS__))\n#define FE2(x, ...) <x> __VA_OPT__(more)", "FE() | FE(1) | FE(1, 2)", "| 1 <1> | 1, 2 <1> more"},
		{"#define GN(a, args...) a __VA_OPT__(+) args", "GN(1) | GN(1, 2)", "1 | 1 + 2"},
		// It is a name like another where no variable arguments are.
		{"#define O(x) __VA_OPT__(x)\n#define B __VA_OPT__(b)", "O(1) | B", "__VA_OPT__(1) | __VA_OPT__(b)"},
	}
	bin := driverBin(t)
	for _, tt := range cases {
		dir := tree(t, map[string]string{"t.c": defs + tt.def + "\n" + tt.calls + "\n"})
		for _, std := range []string{"-std=gnu17", "-std=c99", "-std=c2x", "-std=gnu89"} {
			r := runIn(t, dir, bin, std, "-w", "-E", "-P", "t.c")
			if r.status != 0 || ppTokens(r.stdout) != ppTokens(tt.want) {
				t.Errorf("%s: %s\n%s\n got: %s\nwant: %s\n%s", std, tt.def, tt.calls, strings.TrimSpace(r.stdout), tt.want, r.stderr)
			}
			if checkGcc() {
				if gcc := runIn(t, dir, "gcc", std, "-w", "-E", "-P", "t.c"); gcc.status != 0 || ppTokens(gcc.stdout) != ppTokens(tt.want) {
					t.Errorf("gcc %s: %s\n%s\n gcc: %s\nwant: %s\n%s", std, tt.def, tt.calls, strings.TrimSpace(gcc.stdout), tt.want, gcc.stderr)
				}
			}
		}
	}

	// -dM writes the macro back.
	written := []string{
		"#define F(a,...) f(a __VA_OPT__(,) __VA_ARGS__)",
		"#define G(a,args...) a __VA_OPT__(+ args)",
		"#define S(x,...) [ #__VA_OPT__(x ## x #x __VA_ARGS__) ] ## __VA_OPT__() end",
	}
	dir := tree(t, map[string]string{"t.c": "#define F(a, ...) f(a __VA_OPT__(,) __VA_ARGS__)\n#define G(a, args...) a __VA_OPT__(+ args)\n" +
		"#define S(x, ...) [ #__VA_OPT__( x  ## x #x __VA_ARGS__ ) ] ## __VA_OPT__() end\n"})
	compilers := []string{bin}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, cc := range compilers {
		r := runIn(t, dir, cc, "-w", "-dM", "-E", "t.c")
		var got []string
		for _, line := range strings.Split(r.stdout, "\n") {
			if strings.Contains(line, "__VA_OPT__") {
				got = append(got, ppTokens(line))
			}
		}
		slices.Sort(got)
		for i, line := range written {
			if r.status != 0 || len(got) != len(written) || got[i] != ppTokens(line) {
				t.Errorf("%s -dM: got\n%s\nwant\n%s\n%s", filepath.Base(cc), strings.Join(got, "\n"), strings.Join(written, "\n"), r.stderr)
				break
			}
		}
	}

	// What gcc refuses, in its words.
	for _, tt := range []struct{ def, want string }{
		{"#define A(...) __VA_OPT__", "unterminated __VA_OPT__"},
		{"#define A(...) __VA_OPT__(a", "unterminated __VA_OPT__"},
		{"#define A(...) __VA_OPT__(a (b)", "unterminated __VA_OPT__"},
		{"#define A(...) #__VA_OPT__", "unterminated __VA_OPT__"},
		{"#define A(...) __VA_OPT__ x", "__VA_OPT__ must be followed by an open parenthesis"},
		{"#define A(...) __VA_OPT__ __VA_ARGS__ (x)", "__VA_OPT__ must be followed by an open parenthesis"},
		{"#define A(...) __VA_OPT__(## a)", "'##' cannot appear at either end of __VA_OPT__"},
		{"#define A(...) __VA_OPT__(a ##)", "'##' cannot appear at either end of __VA_OPT__"},
		{"#define A(...) __VA_OPT__(##)", "'##' cannot appear at either end of __VA_OPT__"},
		{"#define A(...) __VA_OPT__(a __VA_OPT__(b))", "__VA_OPT__ may not appear in a __VA_OPT__"},
		{"#define A(x, ...) __VA_OPT__(# y)", "'#' is not followed by a macro parameter"},
		{"#define A(x, ...) __VA_OPT__(x #)", "'#' is not followed by a macro parameter"},
		{"#define A(...) ## __VA_OPT__(a)", "'##' cannot appear at either end of a macro expansion"},
		{"#define A(...) __VA_OPT__(a) ##", "'##' cannot appear at either end of a macro expansion"},
		{"#define A(...) __VA_OPT__(a ## __VA_ARGS__ ## b)\nA(ID(1))", `pasting ")" and "b" does not give a valid preprocessing token`},
	} {
		dir := tree(t, map[string]string{"t.c": defs + tt.def + "\n"})
		for _, cc := range compilers {
			if r := runIn(t, dir, cc, "-E", "-P", "-o", os.DevNull, "t.c"); r.status == 0 || !strings.Contains(r.stderr, tt.want) || strings.Count(r.stderr, "t.c:") < 1 {
				t.Errorf("%s: %s: status %d, want %q:\n%s", filepath.Base(cc), tt.def, r.status, tt.want, r.stderr)
			}
		}
	}
}

// TestVariableNames: __VA_ARGS__ and __VA_OPT__ outside the replacement list
// of a macro with "...". gcc 13 takes them as identifiers and says that they
// can only appear there: a warning, an error with -pedantic-errors or -Werror.
// Pedantic in a strict mode before C2X it says of every __VA_OPT__, the right
// ones too, that it is not available. Not in a system header nor in skipped
// lines. gaston said nothing.
func TestVariableNames(t *testing.T) {
	src := strings.Join([]string{
		"#define H(x) __VA_OPT__(x) __VA_ARGS__",
		"#define I __VA_OPT__(x) __VA_ARGS__",
		"int __VA_OPT__;",
		"#ifdef __VA_OPT__",
		"#endif",
		"#define __VA_OPT__ 1",
		"#undef __VA_OPT__",
		"#define R(__VA_OPT__) 1",
		"#define S(x...) __VA_OPT__(x) __VA_ARGS__",
		"#define __VA_ARGS__ 2",
		"#undef __VA_ARGS__",
		"#define T(__VA_ARGS__) 1",
		"#if 0",
		"int __VA_ARGS__ = __VA_OPT__;",
		"#define U __VA_ARGS__",
		"#endif",
		"#if defined(__VA_OPT__) || __VA_ARGS__",
		"#endif",
		"#define OK(a, ...) a __VA_OPT__(a) __VA_ARGS__ ... __VA_ARGS__",
		"#define V ... __VA_ARGS__",
		"#define W(a) ... __VA_ARGS__",
		"#include <vs.h>",
		"int x = OK(1,",
		" __VA_ARGS__);",
	}, "\n") + "\n"
	dir := tree(t, map[string]string{"t.c": src,
		"sys/vs.h": "#define SYS(x) __VA_ARGS__ __VA_OPT__\nint __VA_ARGS__;\n#define SV(...) __VA_OPT__(1)\n"})
	const (
		args  = "__VA_ARGS__ can only appear in the expansion of a C99 variadic macro"
		opt   = "__VA_OPT__ can only appear in the expansion of a C++20 variadic macro"
		notC  = "__VA_OPT__ is not available until C2X"
		right = "right" // a __VA_OPT__ where it belongs
	)
	uses := []struct {
		line int
		what string
	}{
		{1, opt}, {1, args}, {2, opt}, {2, args}, {3, opt}, {4, opt}, {6, opt}, {7, opt}, {8, opt}, {9, opt}, {9, args}, {10, args},
		{11, args}, {12, args}, {17, opt}, {17, args}, {19, right}, {20, args}, {21, args}, {24, args},
	}
	said := func(beforeC2X bool) (out []string) {
		for _, u := range uses {
			what := u.what
			if beforeC2X && what != args {
				what = notC
			}
			if what != right {
				out = append(out, fmt.Sprintf("t.c:%d: %s", u.line, what))
			}
		}
		return out
	}
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, tt := range []struct {
		opts  string
		want  []string
		fails bool
	}{
		{"", said(false), false},
		{"-pedantic", said(false), false},
		{"-std=c99", said(false), false},
		{"-std=c11 -Wall -Wextra", said(false), false},
		{"-std=gnu99 -pedantic", said(false), false},
		{"-std=c2x -pedantic", said(false), false},
		{"-std=c99 -pedantic", said(true), false},
		{"-std=c89 -Wpedantic", said(true), false},
		{"-std=c17 -pedantic -Wno-pedantic", said(false), false},
		{"-pedantic-errors", said(false), true},
		{"-Werror", said(false), true},
		{"-std=c89 -pedantic-errors", said(true), true},
		{"-w", nil, false},
		{"-std=c99 -pedantic-errors -w", nil, false},
	} {
		for _, cc := range compilers {
			r := runIn(t, dir, cc, append(strings.Fields(tt.opts), "-isystem", "sys", "-E", "-P", "-o", os.DevNull, "t.c")...)
			var got []string
			for _, line := range saidOf(r.stderr) {
				if strings.Contains(line, "__VA_") {
					got = append(got, line)
				}
			}
			if !slices.Equal(got, tt.want) || (r.status != 0) != tt.fails {
				t.Errorf("%s %s: status %d, said\n\t%s\nwant\n\t%s", filepath.Base(cc), tt.opts, r.status,
					strings.Join(got, "\n\t"), strings.Join(tt.want, "\n\t"))
			}
		}
	}
}

// TestVariadicMacroPedantic: what gcc 13 says of variadic macros when it is
// pedantic, and gaston did not: that the named variable parameter is not ISO
// C's, that C90 has no variadic macro, both of -Wvariadic-macros, and, in a
// strict mode before C2X, that a call gives nothing for the "...". The last is
// said where the call ends, and not for a macro of a system header.
func TestVariadicMacroPedantic(t *testing.T) {
	src := strings.Join([]string{
		"#define AV(fmt, ...) fmt",
		"#define NV(fmt, a...) fmt",
		"int a = AV(",
		" 1",
		" )",
		" + NV(2",
		");",
		"#include <sm.h>",
		"int b = SM(1) + SM(",
		"2);",
		"#define E(...) 0",
		"int c = E() + E( ) + AV(3 , ) + AV(4, 5) AV();",
		"#if AV(1)",
		"#endif",
		"#define W(x) AV(x)",
		"int d = W(4) +",
		" W(5);",
		"int e = SP(1);",
		"#define X SM(2)",
		"int f = X;",
		"#define TWO(a, b, ...) a",
		"int g = TWO(1, 2) + TWO(1, 2, ) + TWO(1, 2, 3);",
		"#if 0",
		"#define SK(a...) AV(1)",
		"int h = AV(1);",
		"#endif",
		"#define NN(a...) 0",
		"int i = NN() + NN(1) + NV(1);",
	}, "\n") + "\n"
	dir := tree(t, map[string]string{"t.c": src, "sys/sm.h": "#define SM(a, ...) a\n#define SN(a, b...) a\n#define SP(a) SM(a)\n"})
	const (
		named = 1 << iota
		anon
		noArg
	)
	at := map[int][]int{named: {2, 27}, anon: {1, 11, 21}, noArg: {5, 7, 12, 13, 16, 17, 22, 28}}
	text := map[int]string{named: namedVariadic, anon: anonVariadic, noArg: noVariable}
	said := func(which int) (out []string) {
		byLine := map[int]string{}
		for kind, lines := range at {
			for _, line := range lines {
				if which&kind != 0 {
					byLine[line] = fmt.Sprintf("t.c:%d: %s", line, text[kind])
				}
			}
		}
		for _, line := range slices.Sorted(maps.Keys(byLine)) {
			out = append(out, byLine[line])
		}
		return out
	}
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, tt := range []struct {
		opts  string
		which int
		fails bool
	}{
		{"", 0, false},
		{"-std=c89 -Wvariadic-macros", 0, false},
		{"-pedantic", named, false},
		{"-std=c2x -pedantic", named, false},
		{"-std=c99 -pedantic", named | noArg, false},
		{"-std=c89 -pedantic", named | anon | noArg, false},
		{"-std=gnu89 -pedantic", named | anon, false},
		{"-std=c89 -pedantic -Wno-variadic-macros", noArg, false},
		{"-std=c99 -pedantic -w", 0, false},
		{"-std=c99 -pedantic -Wno-pedantic", 0, false},
		{"-std=c11 -pedantic-errors", named | noArg, true},
		{"-std=c99 -pedantic -Werror", named | noArg, true},
		{"-Werror=pedantic", named, true},
		{"-pedantic -Werror=variadic-macros", named, true},
		{"-pedantic -Wno-error=variadic-macros -Werror", named, false},
		{"-std=gnu99 -pedantic-errors -Wno-error=variadic-macros", named, false},
		{"-std=c89 -pedantic-errors -Wno-error=variadic-macros", named | anon | noArg, true}, // noArg has no -W name
		{"-std=c99 -Werror=pedantic", named | noArg, true},
		{"-std=c99 -pedantic-errors -Wno-variadic-macros", noArg, true},
	} {
		for _, cc := range compilers {
			r := runIn(t, dir, cc, append(strings.Fields(tt.opts), "-isystem", "sys", "-c", "-o", os.DevNull, "t.c")...)
			var got []string
			for _, line := range saidOf(r.stderr) {
				if strings.Contains(line, "variadic macro") {
					got = append(got, line)
				}
			}
			if want := said(tt.which); !slices.Equal(got, want) || (r.status != 0) != tt.fails {
				t.Errorf("%s %s: status %d, said\n\t%s\nwant\n\t%s", filepath.Base(cc), tt.opts, r.status,
					strings.Join(got, "\n\t"), strings.Join(want, "\n\t"))
			}
		}
	}
}

// TestEmptyMacroArguments: C90 has no empty macro argument. gcc 13, pedantic in
// a C90 mode, reports each place where a replacement list takes one, other
// than as the operand of #, at the line where the call ends: a warning of
// -Wpedantic. Not for the macro of a system header nor for a call in one.
// gaston said nothing.
func TestEmptyMacroArguments(t *testing.T) {
	dir := tree(t, map[string]string{
		"sys/e.h": "#define SID(x) x\nint s1 SID();\nint s2 UM();\n#define SCALL(x) UM(x)\n#define SWRAP UM()\n",
		"e.c": strings.Join([]string{
			"#include <e.h>",
			"#define ID(x) x",
			"#define TWO(a, b) a b",
			"#define U(a) 0",
			"#define D(a) a a",
			"#define STR(a) #a",
			"#define CAT(a, b) a ## b",
			"#define Z() 1",
			"#define V(a, ...) a __VA_ARGS__",
			"#define VU(a, ...) a",
			"int a1 ID();",
			"int a2 TWO(, );",
			"int a3 TWO(= 1, );",
			"int a4 = U() ;",
			"int a5 D();",
			"const char *a6 = STR();",
			"int CAT(a7, );",
			"int CAT(, a8);",
			"int a9 = Z();",
			"int a10 V(, ) V(= 1, ) VU(, ) ;",
			"int a11 ID(ID());",
			"int a12 SID();",
			"int a13 ID(",
			")",
			";",
			"#if 0",
			"int a14 ID();",
			"#endif",
			"#if 1 ID()",
			"#endif",
			"int a15 V() V( , ,) ;",
		}, "\n") + "\n",
		"f.c": strings.Join([]string{
			"#define UM(x) x",
			"#include <e.h>",
			"#define EMPTY",
			"#define E(...) __VA_ARGS__",
			"#define W(x) UM(x)",
			"#define OPT(a, ...) __VA_OPT__(a) 0",
			"#define OBJ UM()",
			"int a1 SID();",
			"int a2 UM(EMPTY);",
			"int a3 E();",
			"int a4 W();",
			"int a5 SCALL();",
			"int a6 SWRAP;",
			"int a7 = OPT() + OPT(, 1) + OPT(,);",
			"int a8 OBJ;",
			"int a9 UM(/* c */);",
		}, "\n") + "\n",
	})
	// "line:macro.argument" for each message, in order.
	places := map[string]string{
		"e.c": "11:ID.1 12:TWO.1 12:TWO.2 13:TWO.2 15:D.1 15:D.1 17:CAT.2 18:CAT.1 20:V.1 20:V.2 20:V.2 20:VU.1 21:ID.1 24:ID.1 29:ID.1 31:V.1 31:V.2 31:V.1",
		"f.c": "10:E.1 11:W.1 11:UM.1 12:UM.1 13:UM.1 14:OPT.1 15:UM.1 16:UM.1",
	}
	message := regexp.MustCompile(`^[a-z.]+:(\d+): invoking macro (\w+) argument (\d+): empty macro arguments are undefined in ISO C90$`)
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, tt := range []struct {
		opts        string
		said, fails bool
	}{
		{"-std=c89 -pedantic", true, false},
		{"-std=gnu89 -pedantic", true, false},
		{"-ansi -Wpedantic", true, false},
		{"-std=iso9899:199409 -pedantic", true, false},
		{"-std=c89 -pedantic-errors", true, true},
		{"-std=gnu89 -Werror=pedantic", true, true},
		{"-std=gnu89 -pedantic -Werror", true, true},
		{"-std=c89", false, false},
		{"-std=c99 -pedantic", false, false},
		{"-pedantic", false, false},
		{"-std=c89 -pedantic -Wno-pedantic", false, false},
		{"-std=gnu89 -pedantic -w", false, false},
	} {
		for file, want := range places {
			if !tt.said {
				want = ""
			}
			for _, cc := range compilers {
				r := runIn(t, dir, cc, append(strings.Fields(tt.opts), "-isystem", "sys", "-E", "-P", "-o", os.DevNull, file)...)
				var got []string
				for _, line := range saidOf(r.stderr) {
					if m := message.FindStringSubmatch(line); m != nil {
						got = append(got, m[1]+":"+m[2]+"."+m[3])
					}
				}
				if strings.Join(got, " ") != want || (r.status != 0) != tt.fails {
					t.Errorf("%s %s %s: status %d, said\n\t%s\nwant\n\t%s", filepath.Base(cc), tt.opts, file, r.status, strings.Join(got, " "), want)
				}
			}
		}
	}
}
