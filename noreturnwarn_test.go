package main

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestNoReturnWarnings: which functions that are declared not to return do so
// all the same, and where the warnings of them stand. The table is gcc's, and
// GASTON_CHECK_GCC compares it with gcc again.
func TestNoReturnWarnings(t *testing.T) {
	table, err := os.ReadFile("testdata/noreturn/warnings.txt")
	if err != nil {
		t.Fatal(err)
	}
	about := regexp.MustCompile(`(?m)^t\.c:(\d+)(?::\d+)?: warning: (?:(function declared 'noreturn' has a 'return' statement)|'noreturn' function does return)$`)
	decls, rows := "", 0
	for _, line := range strings.Split(strings.TrimSpace(string(table)), "\n") {
		if line[0] == '#' {
			continue
		} else if line[0] == '>' {
			decls = line[1:] + "\n"
			continue
		}
		i := strings.LastIndex(line, " ->")
		src, want := line[:i], strings.TrimSpace(line[i+3:])
		rows++
		dir := tree(t, map[string]string{"t.c": decls + strings.ReplaceAll(src, `\n`, "\n") + "\n"})
		for _, cc := range cppCompilers(t) {
			r := runIn(t, dir, cc, "-c", "-o", "t.o", "t.c")
			var got []string
			for _, m := range about.FindAllStringSubmatch(plainQuotes(r.stderr), -1) {
				n, _ := strconv.Atoi(m[1])
				which := "end"
				if m[2] != "" {
					which = "return"
				}
				got = append(got, fmt.Sprintf("%d:%s", n-1, which))
			}
			if got := strings.Join(got, " "); got != want || r.status != 0 {
				t.Errorf("%s: %s\n\tstatus %d, %q, want %q", cc, src, r.status, got, want)
			}
		}
	}
	if rows < 170 {
		t.Errorf("%d rows", rows)
	}
}

func plainQuotes(s string) string {
	return strings.NewReplacer("\u2018", "'", "\u2019", "'").Replace(s)
}

// TestNoReturnWarningModes: the warnings belong to no option but -w, and gcc
// gives the second one only when it compiles the function.
func TestNoReturnWarningModes(t *testing.T) {
	dir := tree(t, map[string]string{
		"t.c": "_Noreturn void f(void) { return; }\nvoid abort(void) { return; }\n",
		"i.c": "#include <h.h>\n", "sys/h.h": "_Noreturn void f(void) { return; }\n",
	})
	const has, does = "function declared 'noreturn' has a 'return' statement", "'noreturn' function does return"
	for _, tt := range []struct {
		args      string
		has, does int
		status    int
	}{
		{"t.c", 2, 2, 0},
		{"-Wno-attributes t.c", 2, 2, 0},
		{"-w t.c", 0, 0, 0},
		{"-fsyntax-only t.c", 2, 0, 0},
		{"-ffreestanding t.c", 1, 1, 0},
		{"-fno-builtin-abort t.c", 1, 1, 0},
		{"-isystem sys i.c", 0, 0, 0},
		{"-I sys i.c", 1, 1, 0},
		{"-Werror t.c", 2, -1, 1},
	} {
		for _, cc := range cppCompilers(t) {
			r := runIn(t, dir, cc, append([]string{"-c", "-o", "t.o"}, strings.Fields(tt.args)...)...)
			out := plainQuotes(r.stderr)
			if n := strings.Count(out, has); n != tt.has || (r.status != 0) != (tt.status != 0) {
				t.Errorf("%s %s: status %d, %d times %q:\n%s", cc, tt.args, r.status, n, has, out)
			}
			if n := strings.Count(out, does); tt.does >= 0 && n != tt.does {
				t.Errorf("%s %s: %d times %q:\n%s", cc, tt.args, n, does, out)
			}
		}
	}
}
