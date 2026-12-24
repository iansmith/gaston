package main

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestShiftCount: a constant shift by the width of the type or more has gcc's
// value where a constant is needed.
func TestShiftCount(t *testing.T) {
	sameAsGcc(t, "testdata/shift_count.c")
}

// TestShiftWarnings: gaston gives the warnings of gcc for shifts, and refuses
// what gcc refuses.
func TestShiftWarnings(t *testing.T) {
	requireInterop(t)
	bin := driverBin(t)
	shift := regexp.MustCompile(`(?m)^[^ ]*a\.c:\d+(?::\d+)?: warning: (.*shift count.*?|result of .*?)(?: \[-W.*\])?$`)
	warnings := 0
	for _, src := range []string{
		`int x = 1 << 32;`,
		`int x = 1 << 40;`,
		`int x = 1 << -1;`,
		`int x = 1 >> 32;`,
		`int x = 1 >> -1;`,
		`int x = -1 << 2;`,
		`int x = -1 >> 1;`,
		`int x = -1 >> 40;`,
		`int x = 1 << 31;`,
		`int x = 3 << 31;`,
		`int x = 2 << 31;`,
		`unsigned x = 1u << 32;`,
		`long x = 1L << 64;`,
		`long x = 1L << 63;`,
		`unsigned long x = 1ul >> 64;`,
		`int a[1 << 32];`,
		`enum { A = 1 << 33 };`,
		`enum { A = 3 << 31 };`,
		`enum { A = -1 << 1 };`,
		`enum { A = 1 >> 33 };`,
		`_Static_assert((1 << 32) == 0, "");`,
		`_Static_assert(-1 << 1 == -2, "");`,
		`int f(int a) { return a << 32; }`,
		`int f(int a) { return a >> 32; }`,
		`int f(int a) { return a << -1; }`,
		`int f(int a) { return a >> -1; }`,
		`int f(long a) { return a << 64; }`,
		`int f(int a) { a <<= 32; return a; }`,
		`int f(int a) { a >>= -1; return a; }`,
		`int f(void) { return 1 << 32; }`,
		`int f(void) { return -1 >> 33; }`,
		`int f(int a) { switch (a) { case 1 << 32: return 1; } return 0; }`,
		`struct s { int a : 1 << 32; };`,
		`struct s { int a : (1 << 32) + 1; };`,
		`int f(int a) { return sizeof(a << 32); }`,
		`int f(int a) { return 0 ? a << 32 : a; }`,
		`int x = 0 ? 1 << 32 : 3;`,
		`int x = 0 && 1 << 32;`,
		`int x = (short)1 << 20;`,
		`int f(char a) { return a << 31; }`,
		`int f(char a) { return a << 32; }`,
		`int f(int a) { return 1 << (unsigned char)255; }`,
		`long x = 1 << 31;`,
		`int x = 1.0 ? 5 << 30 : 0;`,
		`__int128 x = (__int128)1 << 128;`,
		`__int128 x = (__int128)1 << 100;`,
		`static int x[] = { 1 << 32, -1 >> 32, -5 << 33, 7 >> 100 };`,
		`long x = 3L << 63;`,
		`long x = -5L << 62;`,
		`int f(void) { return (-0x7fffffff - 1) << 1; }`,
		`unsigned x = 3u << 31;`,
		`typedef int T; int x = (T)3 << 31;`,
		`int f(void) { if (0) return 1 << 32; return 0; }`,
		`int f(int a) { return 1 || a << 32; }`,
		`int f(int a) { return a || a << 32; }`,
		`int f(int a) { return 1 ? a : a << 32; }`,
		`int f(int a) { return a ? 1 << 33 : a << 32; }`,
		`int f(int a) { return ({ a << 32; }); }`,
		`int f(int a) { for (a = 1 << 32; a < 1 << 33; a <<= 40) ; return a; }`,
		`int f(int a) { static int x = 1 << 32; int y[2] = { a << 32, 1 << -1 }; return x + y[0]; }`,
		`int f(int a) { int y[(1 << 32) + 4]; return sizeof y; }`,
		`struct s { int x; } v = { .x = 1 << 32 }; struct s *p = &(struct s){ 1 >> 40 };`,
		`int f(int a) { __typeof__(a << 32) b = a; return b; }`,
		`int g(int); int f(int a) { return g(a << 32); }`,
		`int f(_Bool a, short b) { return (a << 32) + (b >> 32) + (a << 31); }`,
		`int f(int a) { return a << 32L; }`,
		`int f(int a) { return a << 4294967296; }`,
		`int f(int a) { return a << 0x8000000000000000; }`,
		`int f(int a) { return a << (0 ? 2 : 32); }`,
		`int f(__int128 a) { return a << 128; }`,
		`int f(__int128 a) { return a << 64; }`,
		`int f(int a) { enum { S = 32 }; return a << S; }`,
		`int f(int a) { const int s = 32; return a << s; }`,
		`int f(int a) { return !(a << 32) && -(1 << 32); }`,
		`int f(int a[]) { return a[1 << 32]; }`,
		`int a[3] = { [1 << 32] = 5 };`,
		`int f(int a) { switch (a >> 32) { default: ; } while (a >> 33) ; do ; while (a >> 34); return 0; }`,
		`int f(int a) { a = a << 32, a = a >> 32; return a; }`,
		`unsigned long x = (unsigned long)1 << 32 | 1 << 32;`,
		`_Static_assert(1 << 32 == 0, "x");`,
		`int x = sizeof(int[1 << 32]);`,
		`int x = 0x7fffffff << 1;`,
		`int x = 100000 * 0 + (4 << 30);`,
	} {
		dir := tree(t, map[string]string{"a.c": src + "\n"})
		check := func(flags ...string) (count int) {
			said := func(cc string) (bool, []string) {
				r := runIn(t, dir, cc, append([]string{"-c", "-o", filepath.Join(dir, "a.o"), "a.c"}, flags...)...)
				var lines []string
				for _, m := range shift.FindAllStringSubmatch(strings.NewReplacer("‘", "'", "’", "'").Replace(r.stderr), -1) {
					lines = append(lines, m[1])
				}
				slices.Sort(lines)
				return r.status == 0, lines
			}
			wantOK, want := said("gcc")
			ok, got := said(bin)
			if ok != wantOK || ok && !slices.Equal(got, want) {
				t.Errorf("%s %v\n\tgaston %v %q\n\tgcc    %v %q", src, flags, ok, got, wantOK, want)
			}
			return len(want)
		}
		warnings += check()
		if strings.Contains(src, " 31;") { // no warning for the bits in C90
			check("-std=gnu90")
		}
	}
	if warnings < 70 {
		t.Errorf("gcc has only %d warnings", warnings)
	}

	// Each has its option.
	dir := tree(t, map[string]string{"a.c": "int f(int a) { return (a << 32) + (a >> -1) + (3 << 31); }\n"})
	for _, tt := range []struct {
		flags string
		want  []string
	}{
		{"-Wno-shift-count-overflow -Wno-shift-count-negative", []string{"result of"}},
		{"-Wno-shift-overflow -Wno-shift-count-negative", []string{"left shift count >="}},
		{"-Wno-shift-overflow -Wno-shift-count-overflow", []string{"right shift count is negative"}},
		{"-Werror=shift-count-overflow -Wno-shift-overflow -Wno-shift-count-negative", []string{"error: left shift count >= width of type"}},
	} {
		for _, cc := range []string{bin, "gcc"} {
			r := runIn(t, dir, cc, append(strings.Fields(tt.flags), "-c", "-o", filepath.Join(dir, "a.o"), "a.c")...)
			ok := strings.Count(r.stderr, "a.c:1") == len(tt.want) && (r.status != 0) == strings.Contains(tt.flags, "=")
			for _, w := range tt.want {
				ok = ok && strings.Contains(r.stderr, w)
			}
			if !ok {
				t.Errorf("%s %s: exit %d, %q", cc, tt.flags, r.status, r.stderr)
			}
		}
	}
}
