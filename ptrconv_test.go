package main

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// TestPointerConversions: a conversion between a pointer and an integer, or
// between pointers to incompatible types, needs no cast: gaston warns, as gcc
// 13 does, and converts as with a cast. The options act on the warnings by
// gcc's names for them. The mismatches of the conditional operator have none.
func TestPointerConversions(t *testing.T) {
	const file = "testdata/ptrconv/run.c"
	sameAsGcc(t, file)
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	dir := tree(t, map[string]string{"a.c": string(src)})
	// gcc's warning of the casts to __int128 is another one, which gaston does
	// not have.
	// said returns the exit status and the lines with a diagnostic of a kind.
	said := func(cc, opts, kind string) (int, []string) {
		r := runIn(t, dir, cc, append(strings.Fields(opts), "-Wno-pointer-to-int-cast", "-c", "-o", os.DevNull, "a.c")...)
		var lines []string
		for _, l := range strings.Split(r.stderr, "\n") {
			if f := strings.SplitN(l, ":", 3); len(f) == 3 && f[0] == "a.c" && strings.Contains(f[2], kind+": ") {
				lines = append(lines, f[1])
			}
		}
		return r.status, lines
	}
	bin := driverBin(t)
	for _, tt := range []struct {
		opts             string
		status           int
		warnings, errors int
	}{
		{"", 0, 68, 0},
		{"-fpermissive", 0, 68, 0},
		{"-w", 0, 0, 0},
		{"-w -pedantic-errors", 0, 0, 0},
		{"-Werror", 1, 0, 68},
		{"-Wno-int-conversion", 0, 10, 0},
		{"-Wno-int-conversion -Wno-incompatible-pointer-types", 0, 3, 0},
		{"-Werror=int-conversion", 1, 10, 58},
		{"-Werror -Wno-error=int-conversion", 1, 58, 10},
	} {
		check := func(cc string) (warned, refused []string) {
			t.Helper()
			status, warned := said(cc, tt.opts, "warning")
			_, refused = said(cc, tt.opts, "error")
			if status != tt.status || len(warned) != tt.warnings || len(refused) != tt.errors {
				t.Errorf("%s %q: status %d, %d warnings, %d errors; want %d, %d, %d", cc, tt.opts,
					status, len(warned), len(refused), tt.status, tt.warnings, tt.errors)
			}
			return warned, refused
		}
		warned, refused := check(bin)
		if checkGcc() {
			gccWarned, gccRefused := check("gcc")
			if !slices.Equal(warned, gccWarned) || !slices.Equal(refused, gccRefused) {
				t.Errorf("%q: warnings in lines %v, errors in lines %v; gcc has %v and %v", tt.opts, warned, refused, gccWarned, gccRefused)
			}
		}
	}
}
