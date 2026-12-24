package main

import (
	"os"
	"sort"
	"strings"
	"testing"
)

// The warnings that gcc 13 gives without being asked for what an expression
// would compute (evalwarn.go). Each has a file testdata/warn_<name>.c whose
// lines have gcc's warnings or none, so that the places where gcc is silent
// are tested with those where it is not, and a class that the options act on.

// classOutcome is what a compiler does with a program that has one warning
// of a class, under some options: silent, printed or an error (s, p, e).
type classOutcome struct {
	opts string
	want byte
}

// checkWarningClass compiles src, which has one warning of the class that is
// on by default and whose text is given, with the options that act on a
// class. The outcomes are gcc 13's. GASTON_CHECK_GCC=1 asks gcc again.
func checkWarningClass(t *testing.T, class, text, src string) {
	t.Helper()
	checkClassOutcomes(t, class, text, src, []classOutcome{
		{"", 'p'}, {"-Wall -Wextra -pedantic", 'p'}, {"-pedantic-errors", 'p'},
		{"-w", 's'}, {"-w -Werror", 's'}, {"-Werror -w", 's'},
		{"-Werror", 'e'}, {"-Wall -Werror", 'e'}, {"-Werror -Wno-error", 'p'},
		{"-Wno-" + class, 's'}, {"-Wno-" + class + " -Werror", 's'}, {"-Werror -Wno-" + class, 's'},
		{"-Wno-" + class + " -W" + class, 'p'}, {"-W" + class + " -Wno-" + class, 's'},
		{"-Werror=" + class, 'e'}, {"-Werror=" + class + " -w", 's'},
		{"-Wno-" + class + " -Werror=" + class, 'e'}, {"-Werror=" + class + " -Wno-" + class, 's'},
		{"-Wno-error=" + class + " -Werror", 'p'}, {"-Werror -Wno-error=" + class, 'p'},
		{"-Werror=" + class + " -Wno-error=" + class, 'p'}, {"-Wno-error=" + class + " -Werror=" + class, 'e'},
		{"-Wno-error=" + class, 'p'},
	})
}

// checkWallWarningClass is checkWarningClass for a class that is off by
// default and that -Wall turns on, and no other group of warnings.
func checkWallWarningClass(t *testing.T, class, text, src string) {
	t.Helper()
	checkClassOutcomes(t, class, text, src, []classOutcome{
		{"", 's'}, {"-Wextra", 's'}, {"-pedantic", 's'}, {"-pedantic-errors", 's'}, {"-Werror", 's'},
		{"-Wall", 'p'}, {"-Wall -Wextra -pedantic", 'p'}, {"-W" + class, 'p'},
		{"-Wall -w", 's'}, {"-w -W" + class, 's'},
		{"-Wall -Wno-" + class, 's'}, {"-Wno-" + class + " -Wall", 's'},
		{"-W" + class + " -Wno-" + class, 's'}, {"-Wno-" + class + " -W" + class, 'p'},
		{"-Wall -Werror", 'e'}, {"-Werror -Wall", 'e'}, {"-W" + class + " -Werror", 'e'},
		{"-Wall -Werror -Wno-error", 'p'}, {"-Wall -Werror -Wno-" + class, 's'},
		{"-Werror=" + class, 'e'}, {"-Wall -Werror=" + class, 'e'}, {"-Werror=" + class + " -w", 's'},
		{"-Werror=" + class + " -Wno-" + class, 's'}, {"-Wno-" + class + " -Werror=" + class, 'e'},
		{"-Wno-error=" + class, 's'}, {"-Wall -Wno-error=" + class, 'p'},
		{"-Wall -Werror -Wno-error=" + class, 'p'}, {"-Wall -Wno-error=" + class + " -Werror", 'p'},
		{"-Werror=" + class + " -Wno-error=" + class, 'p'}, {"-Wno-error=" + class + " -Werror=" + class, 'e'},
	})
}

func checkClassOutcomes(t *testing.T, class, text, src string, rows []classOutcome) {
	t.Helper()
	bin := driverBin(t)
	dir := tree(t, map[string]string{"a.c": src})
	for _, tt := range rows {
		args := append(strings.Fields(tt.opts), "-c", "-o", os.DevNull, "a.c")
		outcome := func(cc string) (byte, string) {
			got := runIn(t, dir, cc, args...)
			switch {
			case got.status != 0:
				return 'e', got.stderr
			case strings.Contains(got.stderr, "warning:"):
				return 'p', got.stderr
			}
			return 's', got.stderr
		}
		got, said := outcome(bin)
		if got != tt.want {
			t.Errorf("%s %q: outcome %c, want %c\n%s", class, tt.opts, got, tt.want, said)
			continue
		}
		wantText := map[byte]string{'p': "warning: " + text, 'e': "error: " + text + " [-Werror=" + class + "]"}[got]
		if !strings.Contains(said, wantText) {
			t.Errorf("%s %q: no %q in\n%s", class, tt.opts, wantText, said)
		}
		if checkGcc() {
			if gcc, said := outcome("gcc"); gcc != tt.want {
				t.Errorf("%s %q: gcc's outcome is %c, the test wants %c\n%s", class, tt.opts, gcc, tt.want, said)
			}
		}
	}
}

// checkWarningsIn compiles a.c of files, which has headers in sys, a system
// directory, and in usr, and requires the warnings want: "file:line: text"
// with what warningLines leaves of a line. GASTON_CHECK_GCC=1 requires them
// of gcc too.
func checkWarningsIn(t *testing.T, files map[string]string, want []string) {
	t.Helper()
	dir := tree(t, files)
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, compiler := range compilers {
		got := runIn(t, dir, compiler, "-isystem", "sys", "-Iusr", "-c", "-o", os.DevNull, "a.c")
		if got.status != 0 {
			t.Fatalf("%s: %s", compiler, got.stderr)
		}
		var warns []string
		for name := range files {
			for _, w := range warningLines(got.stderr, name) {
				warns = append(warns, name+":"+w)
			}
		}
		sort.Strings(warns)
		if strings.Join(warns, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s: warnings\n%s\nwant\n%s", compiler, strings.Join(warns, "\n"), strings.Join(want, "\n"))
		}
	}
}

// TestDivByZeroWarning: "division by zero" where the divisor of / or % is an
// integer constant zero, as gcc 13 has it: 145 warnings in the 311 lines of
// testdata/warn_div_zero.c, and none for a division in an operand that is not
// evaluated or that a constant condition excludes. A macro of a system header
// is silent, one of another header warns where it is defined.
func TestDivByZeroWarning(t *testing.T) {
	checkGccWarnings(t, "warn_div_zero")
	checkWarningClass(t, "div-by-zero", "division by zero", "int f(int x) { return x / 0; }\n")
	header := "#define DIV(a, b) ((a) / (b))\n#define ZERO 0\n#define DIVZ(a) ((a) / 0)\n#define ARG(e) (e)\n" +
		"static inline int fn(int a) { return a / 0; }\n"
	checkWarningsIn(t, map[string]string{
		"sys/s.h": strings.NewReplacer("DIV", "SDIV", "ZERO", "SZERO", "ARG", "SARG", "fn", "sfn").Replace(header),
		"usr/u.h": strings.NewReplacer("DIV", "UDIV", "ZERO", "UZERO", "ARG", "UARG", "fn", "ufn").Replace(header),
		"a.c": "#include <s.h>\n#include \"u.h\"\nint x, y;\nvoid g(void)\n{\n" +
			"\ty = SDIV(x, 0);\n\ty = SDIV(x, SZERO);\n\ty = SDIVZ(x);\n\ty = x / SZERO;\n\ty = SARG(x / 0);\n" +
			"\ty = SARG(x / SZERO);\n\ty = UDIV(x, 0);\n\ty = UDIV(x, SZERO);\n\ty = UDIVZ(x);\n\ty = SDIV(x, UZERO);\n" +
			"\ty = UARG(SDIV(x, 0));\n\ty = SARG(UDIV(x, 0));\n\ty = SARG(SDIVZ(x));\n}\n",
	}, []string{
		"a.c:10: division by zero", "a.c:11: division by zero", "a.c:9: division by zero",
		"usr/u.h:1: division by zero", "usr/u.h:1: division by zero", "usr/u.h:1: division by zero",
		"usr/u.h:3: division by zero", "usr/u.h:5: division by zero",
	})
}

// TestShiftCountWarning: "left shift count >= width of type" and "right shift
// count is negative", with left and right exchanged, where the count is an
// integer constant, as gcc 13 has them: 110 warnings in the 181 lines of
// testdata/warn_shift_count.c. The width is that of the promoted left
// operand, for a bit-field of more than 32 bits its own; the places without a
// warning are those of TestDivByZeroWarning.
func TestShiftCountWarning(t *testing.T) {
	checkGccWarnings(t, "warn_shift_count")
	checkWarningClass(t, "shift-count-overflow", "left shift count >= width of type", "int f(int x) { return x << 32; }\n")
	checkWarningClass(t, "shift-count-overflow", "right shift count >= width of type", "long f(long x) { return x >>= 64; }\n")
	checkWarningClass(t, "shift-count-negative", "left shift count is negative", "int f(int x) { return x <<= -1; }\n")
	checkWarningClass(t, "shift-count-negative", "right shift count is negative", "int f(int x) { return x >> -1; }\n")
	header := "#define SHL(a, b) ((a) << (b))\n#define WIDTH 32\n#define SHRW(a) ((a) >> 32)\n#define ARG(e) (e)\n" +
		"static inline int fn(int a) { return a << -1; }\n"
	checkWarningsIn(t, map[string]string{
		"sys/s.h": strings.NewReplacer("SHL", "SSHL", "WIDTH", "SWIDTH", "SHRW", "SSHRW", "ARG", "SARG", "fn", "sfn").Replace(header),
		"usr/u.h": strings.NewReplacer("SHL", "USHL", "WIDTH", "UWIDTH", "SHRW", "USHRW", "ARG", "UARG", "fn", "ufn").Replace(header),
		"a.c": "#include <s.h>\n#include \"u.h\"\nint x, y;\nvoid g(void)\n{\n" +
			"\ty = SSHL(x, 32);\n\ty = SSHL(x, SWIDTH);\n\ty = SSHRW(x);\n\ty = x << SWIDTH;\n\ty = SARG(x << 32);\n" +
			"\ty = SARG(x >> SWIDTH);\n\ty = USHL(x, 32);\n\ty = USHL(x, SWIDTH);\n\ty = USHRW(x);\n\ty = SSHL(x, UWIDTH);\n" +
			"\ty = UARG(SSHL(x, 32));\n\ty = SARG(USHL(x, 32));\n\ty = SARG(SSHRW(x));\n}\n",
	}, []string{
		"a.c:10: left shift count >= width of type", "a.c:11: right shift count >= width of type", "a.c:9: left shift count >= width of type",
		"usr/u.h:1: left shift count >= width of type", "usr/u.h:1: left shift count >= width of type", "usr/u.h:1: left shift count >= width of type",
		"usr/u.h:3: right shift count >= width of type", "usr/u.h:5: left shift count is negative",
	})
}

// TestOverflowConversionWarning: a constant that a conversion as if by
// assignment changes, as gcc 13 has it: 174 warnings in the 286 lines of
// testdata/warn_overflow_conv.c, in assignments, initializers, arguments and
// return statements, to integer types, enumerations and bit-fields, from
// integer and floating constants. The values and the names of the types are
// gcc's, except that gcc names a typedef and gaston the type it stands for.
// For a macro of a system header the place is where the program uses it.
func TestOverflowConversionWarning(t *testing.T) {
	checkGccWarnings(t, "warn_overflow_conv")
	checkWarningClass(t, "overflow", "unsigned conversion from 'int' to 'unsigned char' changes value from '300' to '44'",
		"unsigned char f(void) { return 300; }\n")
	checkWarningClass(t, "overflow", "overflow in conversion from 'double' to 'int' changes value from '1.0e+10' to '2147483647'",
		"int f(void) { return 1e10; }\n")
	checkWarningClass(t, "overflow", "conversion from 'long unsigned int' to 'unsigned int' changes value from '18446744073709551615' to '4294967295'",
		"void g(unsigned); void f(void) { g(0xffffffffffffffff); }\n")
	checkWarningsIn(t, map[string]string{
		"sys/s.h": "#define SSET(v, c) ((v) = (c))\n" +
			"#define SBIG 300\n" +
			"#define SSETSBIG(v) ((v) = 300)\n" +
			"#define SARG(e) (e)\n" +
			"#define SINIT(n) unsigned char n = 300\n" +
			"#define SDECL(n, c) unsigned char n = c\n" +
			"static inline unsigned char sfn(void) { return 300; }\n",
		"usr/u.h": "#define USET(v, c) ((v) = (c))\n" +
			"#define UBIG 300\n" +
			"#define USETUBIG(v) ((v) = 300)\n" +
			"#define UARG(e) (e)\n" +
			"#define UINIT(n) unsigned char n = 300\n" +
			"#define UDECL(n, c) unsigned char n = c\n" +
			"static inline unsigned char ufn(void) { return 300; }\n",
		"a.c": "#include <s.h>\n" +
			"#include \"u.h\"\n" +
			"unsigned char x, y;\n" +
			"SINIT(g1);\n" +
			"SDECL(g2, 300);\n" +
			"SDECL(g3, SBIG);\n" +
			"UINIT(g4);\n" +
			"UDECL(g5, 300);\n" +
			"UDECL(g6, SBIG);\n" +
			"SDECL(g7, UBIG);\n" +
			"unsigned char g8 = SBIG;\n" +
			"unsigned char g9 = UBIG;\n" +
			"void g(void)\n" +
			"{\n" +
			"\tSSET(x, 300);\n" +
			"\tSSET(x, SBIG);\n" +
			"\tSSETSBIG(x);\n" +
			"\tx = SBIG;\n" +
			"\tx = SARG(300);\n" +
			"\tSARG(x = 300);\n" +
			"\tSARG(x) = 300;\n" +
			"\tUSETUBIG(x);\n" +
			"\tx = UBIG;\n" +
			"\tUARG(SSET(x, 300));\n" +
			"}\n",
	}, []string{
		"a.c:11: unsigned conversion from 'int' to 'unsigned char' changes value from '300' to '44'",
		"a.c:15: unsigned conversion from 'int' to 'unsigned char' changes value from '300' to '44'",
		"a.c:16: unsigned conversion from 'int' to 'unsigned char' changes value from '300' to '44'",
		"a.c:17: unsigned conversion from 'int' to 'unsigned char' changes value from '300' to '44'",
		"a.c:18: unsigned conversion from 'int' to 'unsigned char' changes value from '300' to '44'",
		"a.c:19: unsigned conversion from 'int' to 'unsigned char' changes value from '300' to '44'",
		"a.c:20: unsigned conversion from 'int' to 'unsigned char' changes value from '300' to '44'",
		"a.c:21: unsigned conversion from 'int' to 'unsigned char' changes value from '300' to '44'",
		"a.c:24: unsigned conversion from 'int' to 'unsigned char' changes value from '300' to '44'",
		"a.c:4: unsigned conversion from 'int' to 'unsigned char' changes value from '300' to '44'",
		"a.c:5: unsigned conversion from 'int' to 'unsigned char' changes value from '300' to '44'",
		"a.c:6: unsigned conversion from 'int' to 'unsigned char' changes value from '300' to '44'",
		"a.c:8: unsigned conversion from 'int' to 'unsigned char' changes value from '300' to '44'",
		"a.c:9: unsigned conversion from 'int' to 'unsigned char' changes value from '300' to '44'",
		"usr/u.h:2: unsigned conversion from 'int' to 'unsigned char' changes value from '300' to '44'",
		"usr/u.h:2: unsigned conversion from 'int' to 'unsigned char' changes value from '300' to '44'",
		"usr/u.h:2: unsigned conversion from 'int' to 'unsigned char' changes value from '300' to '44'",
		"usr/u.h:3: unsigned conversion from 'int' to 'unsigned char' changes value from '300' to '44'",
		"usr/u.h:5: unsigned conversion from 'int' to 'unsigned char' changes value from '300' to '44'",
		"usr/u.h:7: unsigned conversion from 'int' to 'unsigned char' changes value from '300' to '44'",
	})
	// gcc: "to 'u8' {aka 'unsigned char'}".
	_, warnings := compileWarnings(t, "typedef unsigned char u8; u8 v = 300;")
	if want := "unsigned conversion from 'int' to 'unsigned char' changes value from '300' to '44'"; !strings.Contains(warnings, want) {
		t.Errorf("typedef: warnings %q, want %q", warnings, want)
	}
}

// TestOverflowExpressionWarning: "integer overflow in expression of type
// 'int' results in '-2147483648'" for an operation on integer constants
// whose result does not fit its signed type, as gcc 13 has it: 125 such
// warnings in the 208 lines of testdata/warn_overflow_expr.c, for + - * / %
// and unary minus in int, long, long long and __int128, once for the
// operation that overflows. A constant with such an operation in it gets no
// warning for its conversion.
func TestOverflowExpressionWarning(t *testing.T) {
	checkGccWarnings(t, "warn_overflow_expr")
	checkWarningClass(t, "overflow", "integer overflow in expression of type 'int' results in '-2147483648'",
		"int f(void) { return 2147483647 + 1; }\n")
	checkWarningClass(t, "overflow", "integer overflow in expression '-9223372036854775808' of type 'long int' results in '-9223372036854775808'",
		"long f(void) { return -(-9223372036854775807L - 1); }\n")
	checkWarningsIn(t, map[string]string{
		"sys/s.h": "#define SADD(a, b) ((a) + (b))\n" +
			"#define SMAX 2147483647\n" +
			"#define SNEXT(a) ((a) + 1)\n" +
			"#define SOVER (2147483647 + 1)\n" +
			"#define SARG(e) (e)\n" +
			"static inline int sfn(void) { return 2147483647 + 1; }\n",
		"usr/u.h": "#define UADD(a, b) ((a) + (b))\n" +
			"#define UMAX 2147483647\n" +
			"#define UNEXT(a) ((a) + 1)\n" +
			"#define UOVER (2147483647 + 1)\n" +
			"#define UARG(e) (e)\n" +
			"static inline int ufn(void) { return 2147483647 + 1; }\n",
		"a.c": "#include <s.h>\n" +
			"#include \"u.h\"\n" +
			"int x, y;\n" +
			"void g(void)\n" +
			"{\n" +
			"\ty = SADD(2147483647, 1);\n" +
			"\ty = SADD(SMAX, 1);\n" +
			"\ty = SNEXT(2147483647);\n" +
			"\ty = SNEXT(SMAX);\n" +
			"\ty = SOVER;\n" +
			"\ty = SMAX + 1;\n" +
			"\ty = SARG(2147483647 + 1);\n" +
			"\ty = SARG(SMAX + 1);\n" +
			"\ty = UADD(2147483647, 1);\n" +
			"\ty = UADD(SMAX, 1);\n" +
			"\ty = UNEXT(SMAX);\n" +
			"\ty = UOVER;\n" +
			"\ty = UMAX + 1;\n" +
			"\ty = SADD(UMAX, 1);\n" +
			"\ty = SNEXT(UMAX);\n" +
			"\ty = UARG(SADD(SMAX, 1));\n" +
			"\ty = SARG(UADD(SMAX, 1));\n" +
			"\ty = UARG(SOVER);\n" +
			"\ty = SARG(UOVER);\n" +
			"}\n",
	}, []string{
		"a.c:11: integer overflow in expression of type 'int' results in '-2147483648'",
		"a.c:12: integer overflow in expression of type 'int' results in '-2147483648'",
		"a.c:13: integer overflow in expression of type 'int' results in '-2147483648'",
		"a.c:18: integer overflow in expression of type 'int' results in '-2147483648'",
		"usr/u.h:1: integer overflow in expression of type 'int' results in '-2147483648'",
		"usr/u.h:1: integer overflow in expression of type 'int' results in '-2147483648'",
		"usr/u.h:1: integer overflow in expression of type 'int' results in '-2147483648'",
		"usr/u.h:3: integer overflow in expression of type 'int' results in '-2147483648'",
		"usr/u.h:4: integer overflow in expression of type 'int' results in '-2147483648'",
		"usr/u.h:4: integer overflow in expression of type 'int' results in '-2147483648'",
		"usr/u.h:6: integer overflow in expression of type 'int' results in '-2147483648'",
	})
}

// TestSizeofArrayArgumentWarning: "'sizeof' on array function parameter 'a'
// will return size of 'int *'", as gcc 13 has it: 109 warnings in the 144
// lines of testdata/warn_sizeof_array.c, for a parameter declared with [],
// with a bound, with qualifiers or "static" in the brackets, with a typedef
// of an array type or in an old-style definition, through parentheses,
// __extension__ and *&, whether or not the sizeof is evaluated; none for a
// parameter that is declared as a pointer, for _Alignof and typeof, or for
// sizeof of anything else that has the parameter in it. The pointer type is
// spelled as gcc spells it. A sizeof that a macro of a system header writes
// is silent, as in gcc.
func TestSizeofArrayArgumentWarning(t *testing.T) {
	checkGccWarnings(t, "warn_sizeof_array")
	checkWarningClass(t, "sizeof-array-argument", "'sizeof' on array function parameter 'a' will return size of 'int *'",
		"int f(int a[4]) { return sizeof(a); }\n")
	checkWarningsIn(t, map[string]string{
		"sys/s.h": "#define SSIZE(x) sizeof(x)\n" +
			"#define SCOUNT(x) (sizeof(x) / sizeof((x)[0]))\n" +
			"#define SID(x) (x)\n" +
			"#define SOFF(t, m) __builtin_offsetof(t, m)\n" +
			"struct ss { int m[16]; };\n" +
			"static inline int sfn(char a[]) { return sizeof(a); }\n",
		"usr/u.h": "#define USIZE(x) sizeof(x)\n" +
			"#define UCOUNT(x) (sizeof(x) / sizeof((x)[0]))\n" +
			"#define UID(x) (x)\n" +
			"static inline int ufn(char a[]) { return sizeof(a); }\n",
		"a.c": "#include <s.h>\n" +
			"#include \"u.h\"\n" +
			"int y;\n" +
			"void g1(char a[]) { y = SSIZE(a); }\n" +
			"void g2(char a[]) { y = SCOUNT(a); }\n" +
			"void g3(char a[]) { y = sizeof(SID(a)); }\n" +
			"void g4(char a[]) { y = SOFF(struct ss, m[sizeof(a)]); }\n" +
			"void g5(char a[]) { y = USIZE(a); }\n" +
			"void g6(char a[]) { y = UCOUNT(a); }\n" +
			"void g7(char a[]) { y = sizeof(UID(a)); }\n" +
			"void g8(char a[]) { y = USIZE(SID(a)); }\n" +
			"void g9(char a[]) { y = SID(sizeof(a)); }\n" +
			"void g10(char a[]) { y = SID(USIZE(a)); }\n" +
			"void g11(char a[]) { y = UID(SSIZE(a)); }\n",
	}, []string{
		"a.c:10: 'sizeof' on array function parameter 'a' will return size of 'char *'",
		"a.c:12: 'sizeof' on array function parameter 'a' will return size of 'char *'",
		"a.c:6: 'sizeof' on array function parameter 'a' will return size of 'char *'",
		"a.c:7: 'sizeof' on array function parameter 'a' will return size of 'char *'",
		"usr/u.h:1: 'sizeof' on array function parameter 'a' will return size of 'char *'",
		"usr/u.h:1: 'sizeof' on array function parameter 'a' will return size of 'char *'",
		"usr/u.h:1: 'sizeof' on array function parameter 'a' will return size of 'char *'",
		"usr/u.h:2: 'sizeof' on array function parameter 'a' will return size of 'char *'",
		"usr/u.h:4: 'sizeof' on array function parameter 'a' will return size of 'char *'",
	})
	// gcc: "'u8 *' {aka 'unsigned char *'}" and "'int (*)[n]'".
	for src, want := range map[string]string{
		"typedef unsigned char u8; int f(u8 a[]) { return sizeof(a); }": "will return size of 'unsigned char *'",
		"int f(int n, int a[][n]) { return sizeof(a); }":                "will return size of 'int (*)[*]'",
	} {
		if _, warnings := compileWarnings(t, src); !strings.Contains(warnings, want) {
			t.Errorf("%s: warnings %q, want %q", src, warnings, want)
		}
	}
}

// TestParseTimeWarnings: a constant expression that the parser folds has the
// warnings of any other expression, as in gcc 13: an enumerator, a bit-field
// width, the condition of _Static_assert, a constant array bound, the index
// of a designator, an alignment. testdata/warn_parse_time.c has 33 of them in
// 66 lines, of -Woverflow and -Wsizeof-array-argument. In the operand of
// sizeof, _Alignof and typeof gcc warns of nothing that is computed, and
// still of the sizeof of an array parameter. The parser's warnings come
// before those of the rest of the program, so the order is not gcc's when
// there are both.
func TestParseTimeWarnings(t *testing.T) {
	checkGccWarnings(t, "warn_parse_time")
	checkWarningClass(t, "overflow", "integer overflow in expression of type 'int' results in '-2147483648'",
		"void f(int a[(2147483647 + 1 < 0) + 1]);\n")
	checkWarningClass(t, "sizeof-array-argument", "'sizeof' on array function parameter 'a' will return size of 'char *'",
		"int f(char a[]) { char b[sizeof(a)]; return sizeof(b); }\n")
	checkWarningsIn(t, map[string]string{
		"sys/s.h": "#define SMAX 2147483647\n" +
			"#define SNEXT(a) ((a) + 1)\n" +
			"#define SENUM(n) enum { n = 2147483647 + 1 }\n" +
			"#define SARG(e) e\n" +
			"enum { S1 = 2147483647 + 1 };\n",
		"usr/u.h": "#define UMAX 2147483647\n" +
			"#define UNEXT(a) ((a) + 1)\n" +
			"#define UENUM(n) enum { n = 2147483647 + 1 }\n" +
			"#define UARG(e) e\n" +
			"enum { U1 = 2147483647 + 1 };\n",
		"a.c": "#include <s.h>\n" +
			"#include \"u.h\"\n" +
			"enum { A1 = SMAX + 1 };\n" +
			"enum { A2 = SNEXT(2147483647) };\n" +
			"enum { A3 = SNEXT(SMAX) };\n" +
			"SENUM(A4);\n" +
			"SARG(enum { A5 = 2147483647 + 1 });\n" +
			"enum { A6 = UMAX + 1 };\n" +
			"enum { A7 = UNEXT(2147483647) };\n" +
			"enum { A8 = UNEXT(SMAX) };\n" +
			"UENUM(A9);\n" +
			"UARG(enum { A10 = 2147483647 + 1 });\n" +
			"struct s { int m : SNEXT(UMAX) < 0 ? 2 : 3; };\n" +
			"_Static_assert(UNEXT(UMAX) < 0, \"wraps\");\n",
	}, []string{
		"a.c:12: integer overflow in expression of type 'int' results in '-2147483648'",
		"a.c:3: integer overflow in expression of type 'int' results in '-2147483648'",
		"a.c:7: integer overflow in expression of type 'int' results in '-2147483648'",
		"a.c:8: integer overflow in expression of type 'int' results in '-2147483648'",
		"usr/u.h:2: integer overflow in expression of type 'int' results in '-2147483648'",
		"usr/u.h:2: integer overflow in expression of type 'int' results in '-2147483648'",
		"usr/u.h:2: integer overflow in expression of type 'int' results in '-2147483648'",
		"usr/u.h:3: integer overflow in expression of type 'int' results in '-2147483648'",
		"usr/u.h:5: integer overflow in expression of type 'int' results in '-2147483648'",
	})
	// Not folded by the parser, and so not told twice: the bound of a
	// variable length array, a case label.
	for _, src := range []string{
		"int x; void f(void) { int b[x + (2147483647 + 1 < 0)]; (void)b; }",
		"int x, y; void f(void) { switch (x) { case 2147483647 + 1 < 0: y = 1; } }",
		"int y; void f(char a[]) { char c[sizeof(a) + y]; (void)c; }",
	} {
		if _, warnings := compileWarnings(t, src); strings.Count(warnings, "warning:") != 1 {
			t.Errorf("%s: warnings %q, want one", src, warnings)
		}
	}
}

// TestCaseConversionWarning: the value of a case label is converted to the
// type of the switch, and gcc 13 warns of the change as elsewhere; without
// the warning "case 0x100000000:" was silently "case 0:".
func TestCaseConversionWarning(t *testing.T) {
	checkGccWarnings(t, "warn_case_conv")
	checkWarningClass(t, "overflow", "overflow in conversion from 'long int' to 'int' changes value from '4294967296' to '0'",
		"int f(int c) { switch (c) { case 0x100000000: return 1; } return 0; }\n")
}

// TestOverflowConversionPedantic: "int x = 4294967295;" has a warning of
// class overflow with -pedantic only, which __extension__ takes away.
func TestOverflowConversionPedantic(t *testing.T) {
	checkGccWarnings(t, "warn_overflow_ped", "-pedantic")
	dir := tree(t, map[string]string{"a.c": "int x = 4294967295;\n"})
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, compiler := range compilers {
		for opts, want := range map[string]string{
			"": "", "-Wall -Wextra": "", "-Woverflow": "", "-Werror": "", "-pedantic -Wno-overflow": "", "-pedantic -Wno-pedantic": "",
			"-pedantic": "warning", "-Wpedantic": "warning", "-pedantic-errors": "warning", "-pedantic -Werror": "error", "-pedantic -Werror=overflow": "error",
		} {
			got := runIn(t, dir, compiler, append(strings.Fields(opts), "-c", "-o", os.DevNull, "a.c")...)
			said := strings.NewReplacer("‘", "'", "’", "'").Replace(got.stderr)
			if (got.status != 0) != (want == "error") || want == "" && said != "" ||
				want != "" && !strings.Contains(said, want+": overflow in conversion from 'long int' to 'int' changes value from '4294967295' to '-1'") {
				t.Errorf("%s %s: status %d, %q, want %q", compiler, opts, got.status, said, want)
			}
		}
	}
}

// TestEnumIntMismatchWarning: -Wenum-int-mismatch, which -Wall has. An
// enumerated type is compatible with one integer type, which gcc chooses by
// the values of the enumerators (C11 6.7.2.2p4), so that a declaration with
// the one and a declaration with the other of the same object or function
// are no constraint violation; gcc 13 warns because another implementation
// may choose differently. testdata/warn_enum_int.c has the cases, with the
// places where gcc says nothing.
func TestEnumIntMismatchWarning(t *testing.T) {
	checkGccWarnings(t, "warn_enum_int", "-Wall")
	checkWallWarningClass(t, "enum-int-mismatch",
		"conflicting types for 'x' due to enum/integer mismatch; have 'unsigned int'",
		"enum e { A };\nextern enum e x;\nextern unsigned x;\n")
	// Nothing for the declarations of a system header, and the warning where
	// the later declaration is the user's.
	dir := tree(t, map[string]string{
		"sys/s.h": "enum e { A };\nextern enum e x, y;\nextern unsigned x;\n",
		"a.c":     "#include <s.h>\nextern unsigned y;\n",
	})
	want := "a.c:2: conflicting types for 'y' due to enum/integer mismatch; have 'unsigned int'"
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, compiler := range compilers {
		got := runIn(t, dir, compiler, "-Wall", "-isystem", "sys", "-c", "-o", os.DevNull, "a.c")
		var warns []string
		for _, name := range []string{"a.c", "s.h", "sys/s.h"} {
			for _, w := range warningLines(got.stderr, name) {
				warns = append(warns, name+":"+w)
			}
		}
		if got.status != 0 || strings.Join(warns, "\n") != want {
			t.Errorf("%s: status %d, warnings %q, want %q\n%s", compiler, got.status, warns, want, got.stderr)
		}
	}
}

// TestOverflowInConstantExpression: with -pedantic gcc says where a constant
// is needed that comes from an operation that overflowed, and -pedantic-errors
// makes that an error. gaston gave the default warning only, about the
// operation, and took such a constant for the size of an array too. The
// default warning came twice for the bound of a variable length array.
func TestOverflowInConstantExpression(t *testing.T) {
	checkGccWarnings(t, "warn_overflow_const", "-pedantic")
	const sum = "2147483647 + 1"
	checkSeverities(t, []sevTest{
		{ifPedantic, "int xa = " + sum + ";", true},
		{ifPedantic, "static long xa = " + sum + "; (void)xa;", false},
		{ifPedantic, "enum { XA = " + sum + " };", true},
		{ifPedantic, "enum { XA = (" + sum + ") < 0 };", true},
		{ifPedantic, "int xa = (" + sum + ") < 0;", true},
		{ifPedantic, "int xa = (" + sum + ") && 1;", true},
		{ifPedantic, "int xa[] = {[" + sum + " < 0] = 1};", true},
		{ifPedantic, "struct xs { int xb : (" + sum + " < 0) + 1; };", true},
		{ifPedantic, "_Static_assert(" + sum + " < 0, \"\");", true},
		{ifPedantic, "switch (i) { case " + sum + ": ; }", false},
		{ifPedantic, "switch (i) { case " + sum + " > 0: ; }", false},
		{always, "int xa[" + sum + " < 0 ? 3 : 4];", true},
		{always, "int xa[" + sum + " + 2147483647 + 3];", true},
		{always, "_Alignas((" + sum + " < 0) * 8) int xa;", true},
		{always, "static int xa[" + sum + " < 0 ? 3 : 4]; (void)xa;", false},
		{ok, "int xa[" + sum + " < 0 ? 3 : 4]; (void)xa;", false},
		{ok, "int xa = " + sum + "; (void)xa;", false},
		{ok, "int xa __attribute__((aligned((" + sum + " < 0) * 8)));", true},
	})
}
