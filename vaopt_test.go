package main

import (
	"os"
	"path/filepath"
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
