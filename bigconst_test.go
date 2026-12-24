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
		"#if 18446744073709551616 == 0\nunsigned long c = 0xffffffffffffffff, d = 9223372036854775808u;\n#endif\n"
	dir := tree(t, map[string]string{"t.c": src})
	warned := []string{"1: " + unsigned, "1: " + c90, "2: " + unsigned, "3: " + large, "5: " + large}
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
