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

// TestNoReturnConditions: the second warning takes the folding of gcc into
// account, which shows a loop endless or an arm dead. gaston warned of
// "while (&x) ;", "while (a | 1) ;" and "__auto_type p = abort; p();".
func TestNoReturnConditions(t *testing.T) {
	table, err := os.ReadFile("testdata/noreturn/conditions.txt")
	if err != nil {
		t.Fatal(err)
	}
	const known = "_Noreturn void ab(void); void vg(void); int fi(void); "
	about := regexp.MustCompile(`(?m)^t\.c:(\d+)(?::\d+)?: warning: 'noreturn' function does return$`)
	total := 0
	check := func(before, after string, rows [][3]string) {
		src := known + before + "\n"
		for i, r := range rows {
			body := r[1]
			if !strings.HasPrefix(body, "{") {
				body = "{ while (" + body + ") ; }"
			}
			src += strings.ReplaceAll(fmt.Sprintf("_Noreturn void @(%s) %s\n", r[0], body), "@", fmt.Sprint("f", i))
		}
		dir := tree(t, map[string]string{"t.c": src + after + "\n"})
		for _, cc := range cppCompilers(t) {
			r := runIn(t, dir, cc, "-c", "-o", "t.o", "t.c")
			if r.status != 0 {
				t.Errorf("%s: %s: status %d\n%s", cc, before, r.status, r.stderr)
				continue
			}
			got := make(map[string]bool)
			for _, m := range about.FindAllStringSubmatch(plainQuotes(r.stderr), -1) {
				got[m[1]] = true
			}
			for i, r := range rows {
				if warns := got[fmt.Sprint(i+2)]; warns != (r[2] == "end") {
					t.Errorf("%s: %s (%s) %s: warns %v", cc, before, r[0], r[1], warns)
				}
			}
		}
		total += len(rows)
	}
	var before, after, params string
	var rows [][3]string
	for _, line := range strings.Split(strings.TrimSpace(string(table)), "\n") {
		i := strings.LastIndex(line, " ->")
		switch {
		case line[0] == '#':
		case line[0] == '>':
			if len(rows) > 0 {
				check(before, after, rows)
			}
			before, after, rows = strings.TrimSpace(line[1:]), "", nil
		case line[0] == '<':
			after = line[1:]
		case i < 0:
			params = strings.TrimSuffix(line, ":")
		default:
			rows = append(rows, [3]string{params, line[:i], strings.TrimSpace(line[i+3:])})
		}
	}
	check(before, after, rows)
	if total < 1100 {
		t.Errorf("%d rows", total)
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

// TestNoReturnConditions23: so do the constants of C23.
func TestNoReturnConditions23(t *testing.T) {
	table, err := os.ReadFile("testdata/noreturn/conditions23.txt")
	if err != nil {
		t.Fatal(err)
	}
	const known = "_Noreturn void ab(void); void vg(void); int fi(void);\n"
	for _, line := range strings.Split(strings.TrimSpace(string(table)), "\n") {
		src, want, _ := strings.Cut(line, " ->")
		dir := tree(t, map[string]string{"t.c": known + src + "\n"})
		for _, cc := range cppCompilers(t) {
			r := runIn(t, dir, cc, "-std=gnu2x", "-c", "-o", "t.o", "t.c")
			warns := strings.Contains(plainQuotes(r.stderr), "'noreturn' function does return")
			if r.status != 0 || warns != (want == " end") {
				t.Errorf("%s: %s: status %d, warns %v\n%s", cc, src, r.status, warns, r.stderr)
			}
		}
	}
}
