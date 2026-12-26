package main

import (
	"fmt"
	"strings"
	"testing"
)

// TestLooseIntConstants: where an integer constant expression is due gcc 13
// takes other constants as well, and tells of it with -pedantic; not for
// _Alignas, nor for the bound of an array unless its operands are floating.
// gaston refused the shifts and the calls and said nothing of the others.
func TestLooseIntConstants(t *testing.T) {
	const (
		plain    = "-std=gnu17"
		pedantic = "-std=gnu17 -pedantic"
		failing  = "-std=c2x -pedantic-errors"
		is       = " is not an integer constant expression"
	)
	loose := map[string]string{
		"shift":  "1 << 32",
		"call":   `strlen("abc")`,
		"strchr": `__builtin_strchr("ab", 'c') == 0`,
		"float":  "1.5 + 1.5 == 3",
		"cast":   "(int)-1.5 + 2",
		"arms":   "1 ? 2 : (int)(1.5 + 1)",
		"dead":   "1 || f()",
		"null":   "(long)&((char *)0)[3]",
	}
	strict := []string{"(int)1.5", "sizeof(1.5 + 1)", "__builtin_abs(-3)", "1 ? 3 : 1 << 32", "__builtin_isnan(1.0)", "'a' - (char)96u", "K + 1", "_Alignof(double)"}
	places := []struct{ src, msg string }{
		{"enum { E = %s };", "enumerator value for 'E'" + is},
		{"struct s { int b : (%s) + 1; };", "bit-field 'b' width not an integer constant expression"},
		{"struct s { int : (%s) + 1; int c; };", "bit-field '<anonymous>' width not an integer constant expression"},
		{"_Static_assert((%s) + 1, \"\");", "expression in static assertion" + is},
		{"int g(int x) { switch (x) { case %s: return 1; } return 0; }", "case label" + is},
		{"int a[] = { [%s] = 3 };", "array index in initializer" + is},
	}
	files := map[string]string{}
	var rows []saidRow
	add := func(name, src, constant string) string {
		name += ".c"
		files[name] = "unsigned long strlen(const char *); int f(void); enum { K = 2 };\n" + strings.Replace(src, "%s", constant, 1) + "\n"
		return name
	}
	for i, p := range places {
		for kind, constant := range loose {
			name := add(fmt.Sprintf("%s%d", kind, i), p.src, constant)
			rows = append(rows, saidRow{name, plain, nil, false},
				saidRow{name, pedantic, []string{"2: " + p.msg}, false},
				saidRow{name, failing, []string{"2: " + p.msg}, true})
		}
		for j, constant := range strict {
			name := add(fmt.Sprintf("strict%d_%d", i, j), p.src, constant)
			rows = append(rows, saidRow{name, failing, nil, false})
		}
	}
	const variably = "2: variably modified 'a' at file scope"
	for kind, constant := range loose {
		align := add("align_"+kind, "int g(void) { _Alignas((%s) * 0) int x = 0; return x; }", constant)
		bound := add("bound_"+kind, "int a[(%s) + 1];", constant)
		notBound := kind == "shift" || kind == "call"
		rows = append(rows, saidRow{align, plain, []string{"2: requested alignment is not an integer constant"}, true},
			saidRow{bound, plain, []string{variably}, notBound},
			saidRow{bound, failing, []string{variably}, true})
	}
	typedef := add("typedef", "typedef int a[(int)(%s)];", "1.5 + 1")
	rows = append(rows, saidRow{typedef, plain, []string{variably}, false}, saidRow{typedef, failing, []string{variably}, true})
	// In a function the bound is that of a variable length array.
	vla := add("vla", "int g(void) { int a[strlen(%s)]; return sizeof a; }", `"abc"`)
	rows = append(rows, saidRow{vla, plain, nil, false})
	checkSaid(t, tree(t, files), rows, "shift count", "near initialization")
}

// TestShiftCounts: the constant counts that no shift can have. gaston said
// nothing of them.
func TestShiftCounts(t *testing.T) {
	const (
		left     = "left shift count >= width of type"
		right    = "right shift count >= width of type"
		negative = "right shift count is negative"
	)
	sources := []struct {
		src  string
		want string // l, r, n for the messages above
	}{
		{"int a = 1 << 32;", "l"},
		{"int a = 1 >> 40;", "r"},
		{"int f(void) { static int n = 1 << 32; return n; }", "l"},
		{"enum { E = 1 << 32, F = 1 ? 2 : 1 << 32 };", "l"},
		{"int f(int x) { switch (x) { case 1 << 32: return 1; } return 0; }", "l"},
		{"int f(int c) { return c ? 1 << 32 : 0; }", "l"},
		{"int f(int c) { return (0 && 1 << 32) + (1 || 1 << 32) + (0 ? 1 << 32 : 2) + sizeof(1 << 32); }", ""},
		{"int f(int c) { return c << 32 | c >> 32 | c << 31 | (char)c << 32 | (char)c << 31; }", "lrl"},
		{"int f(int c) { c <<= 40; c >>= -1; return c; }", "ln"},
		{"int f(short c) { c <<= 16; c <<= 32; return c; }", "l"},
		{"int f(int c) { const int n = 40; return c << n; }", ""},
		{"int f(int c) { int a[1 << 32 ? 1 : 2]; return sizeof a; }", "l"},
		{"int f(int c) { int a[2] = { c << 33, 1 }, b = c >> 64; return a[0] + b; }", "lr"},
		{"int f(void) { if (0) return 1 << 32; return 0; }", "l"},
		{"long f(long c) { return c << 64 | c >> 63; }", "l"},
		{"__extension__ typedef __int128 T; T f(T c) { return c << 127 | c << 128 | c >> 1000; }", "lr"},
		{"int f(int c) { return ({ int k = c << 32; k; }); }", "l"},
		{"int f(int c) { return _Generic(c << 32, int: c << 33, long: c << 34); }", "ll"},
		{"struct { int b : 3; unsigned c : 9; } s; int f(void) { return s.b << 31 | s.c << 32; }", "l"},
	}
	files := map[string]string{}
	var rows []saidRow
	for i, s := range sources {
		name := fmt.Sprintf("s%d.c", i)
		files[name] = s.src + "\n"
		var want []string
		for _, c := range s.want {
			want = append(want, "1: "+map[rune]string{'l': left, 'r': right, 'n': negative}[c])
		}
		rows = append(rows, saidRow{name, "-std=gnu17", want, false}, saidRow{name, "-Wno-shift-count-overflow -Wno-shift-count-negative", nil, false})
	}
	rows = append(rows, saidRow{"s7.c", "-Werror=shift-count-overflow", []string{"1: " + left, "1: " + right, "1: " + left}, true})
	checkSaid(t, tree(t, files), rows)
}
