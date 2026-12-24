package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestConstantTooLarge: gcc 13 compiles an integer constant that 64 bits do
// not hold, with a pedwarn, and one that is decimal and fits only unsigned
// long, with another: warnings by default, errors with -pedantic-errors. In
// a #if they are the same, and nothing in a group that is skipped.
func TestConstantTooLarge(t *testing.T) {
	const (
		large    = "integer constant is too large for its type"
		unsigned = "integer constant is so large that it is unsigned"
	)
	for _, tt := range []struct {
		src  string
		want []string
	}{
		{"//-std=c2x\nunsigned long long a = 0b11111111111111111111111111111111111111111111111111111111111111111;", []string{"2: " + large}},
		{"unsigned long long a = 18446744073709551616;", []string{"1: " + large}},
		{"unsigned long long a = 0x10000000000000000;", []string{"1: " + large}},
		{"unsigned long long a = 02000000000000000000000;", []string{"1: " + large}},
		{"unsigned long long a = 18446744073709551616u,\nb = 18446744073709551616ull, c = 99999999999999999999L;", []string{"1: " + large, "2: " + large, "2: " + large}},
		{"unsigned long long a = 18446744073709551615;", []string{"1: " + unsigned}},
		// Only the first message where the low 64 bits are more than long holds.
		{"unsigned long long a = 27670116110564327424;", []string{"1: " + large}},
		{"unsigned long long a = 36893488147419103231LL;", []string{"1: " + large}},
		{"#if 36893488147419103231 < 0\nint x;\n#endif", []string{"1: " + large}},
		{"unsigned long long a = 9223372036854775808;\nlong long b = -9223372036854775808LL;", []string{"1: " + unsigned, "2: " + unsigned}},
		{"#define BIG 18446744073709551616\nint x;\nunsigned long long a = BIG;", []string{"3: " + large}},
		{"#if 18446744073709551617 == 1\nint yes;\n#endif\nint *p = &yes;", []string{"1: " + large}},
		{"#if 9223372036854775808 > 0\nint yes;\n#endif\nint *p = &yes;", []string{"1: " + unsigned}},
		{"#if 0 && 0x10000000000000000\n#elif 1 || 18446744073709551615\nint yes;\n#endif\nint *p = &yes;", []string{"1: " + large, "2: " + unsigned}},
		{"#if 0\n18446744073709551616\n#if 18446744073709551616\n#endif\n#endif\nint x;", nil},
		{"unsigned long long a = 18446744073709551615u, b = 0xffffffffffffffff, c = 9223372036854775807, d = 01777777777777777777777;\n" +
			"#if 18446744073709551615u && 0xffffffffffffffff && 9223372036854775807\n#endif", nil},
	} {
		opts := ""
		if rest, found := strings.CutPrefix(tt.src, "//"); found {
			opts, _, _ = strings.Cut(rest, "\n") // binary constants are C2X's
		}
		saidInModes(t, opts, tt.src, tt.want)
	}
}

// TestConstantUnsignedC90: in C90 a decimal constant that long does not hold
// is an unsigned long by the rules. gcc still says that it is unsigned, as a
// plain warning that -pedantic-errors leaves one, and in the program it adds
// that C99 has another type for it.
func TestConstantUnsignedC90(t *testing.T) {
	const (
		large    = "integer constant is too large for its type"
		unsigned = "integer constant is so large that it is unsigned"
		c90      = "this decimal constant is unsigned only in ISO C90"
	)
	src := "unsigned long a = 9223372036854775808;\n#if 18446744073709551615 > 0\nunsigned long b = 18446744073709551616;\n#endif\n" +
		"#if 18446744073709551616 == 0\nunsigned long c = 0xffffffffffffffff, d = 9223372036854775808u;\n#endif\nunsigned long e = 36893488147419103231;\n"
	dir := tree(t, map[string]string{"t.c": src})
	warned := []string{"1: " + unsigned, "1: " + c90, "2: " + unsigned, "3: " + large, "5: " + large, "8: " + large, "8: " + c90}
	for _, cc := range cppCompilers(t) {
		for _, tt := range []struct {
			opts  []string
			fails bool
			want  []string
		}{
			{[]string{"-std=gnu89"}, false, warned},
			{[]string{"-std=c89", "-pedantic"}, false, warned},
			{[]string{"-std=c89", "-w"}, false, nil},
		} {
			status, got := inlineSaid(t, dir, cc, "t.c", tt.opts...)
			if !slices.Equal(got, tt.want) || (status != 0) != tt.fails {
				t.Errorf("%s %v: status %d, said %q, want %q", filepath.Base(cc), tt.opts, status, got, tt.want)
			}
		}
		// The two constants too large are errors with -pedantic-errors; the
		// preprocessor's stops gaston before the compiler's.
		for _, opt := range []string{"-pedantic-errors", "-Werror"} {
			if status, got := inlineSaid(t, dir, cc, "t.c", "-std=gnu89", opt); status == 0 || !slices.Contains(got, "5: "+large) || !slices.Contains(got, "2: "+unsigned) {
				t.Errorf("%s -std=gnu89 %s: status %d, said %q", filepath.Base(cc), opt, status, got)
			}
		}
	}
}

// TestDecimalConstantType: a decimal constant without "u" that long does not
// hold is an unsigned long in C90 and, from C99 on, gcc's next signed type:
// __int128, with the value that is written. The preprocessor has its own
// arithmetic, where the constant is unsigned in every mode.
func TestDecimalConstantType(t *testing.T) {
	is := func(expr, typ string) string {
		return "_Static_assert(_Generic(" + expr + ", " + typ + ": 1, default: 0), \"" + expr + "\");\n"
	}
	holds := func(expr string) string { return "_Static_assert(" + expr + ", \"" + expr + "\");\n" }
	always := is("9223372036854775808u", "unsigned long") + is("0x8000000000000000", "unsigned long") + is("9223372036854775807", "long") +
		is("01000000000000000000000", "unsigned long") + holds("9223372036854775808u > 0 && -9223372036854775807 - 1 < 0") +
		"long long least = -9223372036854775808;\nunsigned long most = 18446744073709551615;\n" +
		"#if !(9223372036854775808 > 0) || 18446744073709551615 != -1 || -9223372036854775808 < 0\n#error the preprocessor has uintmax_t\n#endif\n"
	c99 := is("9223372036854775808", "__int128") + is("9223372036854775808L", "__int128") + is("9223372036854775808LL", "__int128") +
		is("18446744073709551615", "__int128") + is("-9223372036854775808", "__int128") + is("27670116110564327424", "__int128") +
		holds("sizeof(9223372036854775808) == 16") + holds("-9223372036854775808 < 0") + holds("18446744073709551615 != -1") +
		holds("18446744073709551615 * 2 >> 64 == 1") + holds("-9223372036854775808 == -9223372036854775807 - 1") +
		holds("27670116110564327424 == 9223372036854775808") + holds("(long long)-9223372036854775808 < 0")
	c90 := is("9223372036854775808", "unsigned long") + is("9223372036854775808L", "unsigned long") +
		is("9223372036854775808LL", "unsigned long long") + is("-9223372036854775808", "unsigned long") +
		holds("sizeof(9223372036854775808) == 8") + holds("-9223372036854775808 > 0") + holds("18446744073709551615 == -1")
	dir := tree(t, map[string]string{"c99.c": always + c99, "c90.c": always + c90})
	for _, cc := range cppCompilers(t) {
		for _, tt := range []struct{ std, file string }{
			{"-std=gnu17", "c99.c"}, {"-std=c99", "c99.c"}, {"-std=c11", "c99.c"}, {"-std=gnu89", "c90.c"}, {"-std=c89", "c90.c"},
		} {
			if r := runIn(t, dir, cc, tt.std, "-w", "-c", "-o", "/dev/null", tt.file); r.status != 0 {
				t.Errorf("%s %s %s: status %d\n%s", filepath.Base(cc), tt.std, tt.file, r.status, r.stderr)
			}
		}
		// Each file is wrong in the other mode.
		for _, tt := range []struct{ std, file string }{{"-std=gnu89", "c99.c"}, {"-std=gnu17", "c90.c"}} {
			if r := runIn(t, dir, cc, tt.std, "-w", "-c", "-o", "/dev/null", tt.file); r.status == 0 {
				t.Errorf("%s %s %s: accepted", filepath.Base(cc), tt.std, tt.file)
			}
		}
	}
}

// TestFloatConstantRange: gcc warns of a floating constant that its type does
// not hold, which is infinite, and of one that is too small and becomes zero.
// gaston did neither. Its long double has the range of double, which it says
// only where that is the type that was asked for.
func TestFloatConstantRange(t *testing.T) {
	checkGccWarnings(t, "warn_float_range")
	checkWarningClass(t, "overflow", "floating constant exceeds range of 'double'", "double a = 1e400;")
	const src = "long double a = 1e400L;\n"
	dir := tree(t, map[string]string{"a.c": src})
	for opt, want := range map[string]bool{"-w": false, "-Wall": false, "-mlong-double-64": true} {
		r := runIn(t, dir, driverBin(t), opt, "-c", "a.c")
		if r.status != 0 || strings.Contains(r.stderr, "exceeds range of 'long double'") != want {
			t.Errorf("%s: status %d\n%s", opt, r.status, r.stderr)
		}
	}
}
