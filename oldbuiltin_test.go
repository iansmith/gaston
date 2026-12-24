package main

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestOldBuiltinDefinitions: a definition in the old style of a function that
// gcc knows, with other parameters, gets gcc's warnings on the same lines,
// and none with -fno-builtin.
func TestOldBuiltinDefinitions(t *testing.T) {
	requireInterop(t)
	line := regexp.MustCompile(`(?m)^[^ ]*\.c:(\d+)(?::\d+)?: ((?:warning|error): .* built-in prototype)`)
	bin := driverBin(t)
	for _, tt := range []struct {
		src   string
		flags []string
		count int
	}{
		{"first.c", nil, 21},
		{"first.c", []string{"-pedantic"}, 21},
		{"first.c", []string{"-std=c17"}, 21},
		{"first.c", []string{"-fno-builtin"}, 0},
		{"declared.c", nil, 9},
		{"declared.c", []string{"-pedantic"}, 10},
		{"declared.c", []string{"-std=c17"}, 8},
	} {
		said := func(cc string) []string {
			args := append([]string{"-c", "-o", filepath.Join(t.TempDir(), "a.o"), filepath.Join("testdata/oldbuiltin", tt.src)}, tt.flags...)
			out, err := exec.Command(cc, args...).CombinedOutput()
			if err != nil {
				t.Fatalf("%s %v: %v\n%s", cc, args, err, out)
			}
			var lines []string
			for _, m := range line.FindAllStringSubmatch(strings.NewReplacer("‘", "'", "’", "'").Replace(string(out)), -1) {
				lines = append(lines, m[1]+": "+m[2])
			}
			slices.Sort(lines)
			return lines
		}
		want, got := said("gcc"), said(bin)
		if !slices.Equal(got, want) || len(want) != tt.count {
			t.Errorf("%s %v, want %d:\ngaston\n%s\ngcc\n%s", tt.src, tt.flags, tt.count, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}
