package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// unusedWarnings compiles dir/name with the compiler cc, sorted: gcc gives the
// warnings of warn_unused_result after all others of a function.
func unusedWarnings(t *testing.T, cc, dir, name string, opts ...string) []string {
	t.Helper()
	r := runIn(t, dir, cc, append(opts, "-c", "-o", filepath.Join(t.TempDir(), "t.o"), name)...)
	if r.status != 0 {
		t.Fatalf("%s %s: exit %d\n%s", cc, name, r.status, r.stderr)
	}
	warns := warningLines(r.stderr, name)
	slices.Sort(warns)
	return warns
}

func unusedCompilers(t *testing.T) []string {
	if checkGcc() {
		return []string{driverBin(t), "gcc"}
	}
	return []string{driverBin(t)}
}

// TestUnusedResultPositions: for the call of a function whose result should be
// used, in each of the expressions of positions.txt, gaston gives the warnings
// that gcc gives.
func TestUnusedResultPositions(t *testing.T) {
	data, err := os.ReadFile("testdata/unusedresult/positions.txt")
	if err != nil {
		t.Fatal(err)
	}
	kinds := []string{"wur", "nod", "typ", "all"}
	const decls = `__attribute__((warn_unused_result)) int wur(void); [[nodiscard]] int nod(void); ` +
		`enum [[nodiscard]] E { A }; enum E typ(void); [[nodiscard]] __attribute__((warn_unused_result)) enum E all(void); ` +
		`enum F { B }; int f3(int);`
	var exprs []string
	want := map[string][]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		exprs = append(exprs, strings.Join(f[:len(f)-4], " "))
		for i, k := range kinds {
			want[k] = append(want[k], strings.Trim(f[len(f)-4+i], "-"))
		}
	}
	if len(exprs) < 160 {
		t.Fatalf("%d expressions", len(exprs))
	}
	files := map[string]string{}
	for _, k := range kinds {
		src := decls + "\n" // expression i is on line i+2
		for i, e := range exprs {
			src += fmt.Sprintf("int t%d(int x) { %s return 0; }\n", i, strings.ReplaceAll(e, "@", k+"()"))
		}
		files[k+".c"] = src
	}
	dir := tree(t, files)
	for _, cc := range unusedCompilers(t) {
		for _, k := range kinds {
			got := make([]string, len(exprs))
			for _, w := range unusedWarnings(t, cc, dir, k+".c", "-std=gnu2x") {
				var line int
				fmt.Sscanf(w, "%d:", &line)
				mark := ""
				switch {
				case strings.Contains(w, "ignoring return value of type 'enum E', declared with attribute 'nodiscard'"):
					mark = "t"
				case strings.Contains(w, "ignoring return value of '"+k+"', declared with attribute 'nodiscard'"):
					mark = "n"
				case strings.Contains(w, "ignoring return value of '"+k+"' declared with attribute 'warn_unused_result'"):
					mark = "w"
				}
				if line >= 2 && line < len(exprs)+2 {
					got[line-2] += mark
				}
			}
			for i, e := range exprs {
				if g, w := []byte(got[i]), []byte(want[k][i]); true {
					slices.Sort(g)
					slices.Sort(w)
					if string(g) != string(w) {
						t.Errorf("%s: %s with %s: warnings %q, want %q", filepath.Base(cc), e, k, g, w)
					}
				}
			}
		}
	}
}

// TestUnusedResult: the warnings are gcc's for the ways to declare such a
// function or type (declarations), the functions gcc compiles (functions), the
// conversions of the value (casts) and gcc's own declarations (builtins)
// but not the program's functions of those names (own), and the reason of
// a nodiscard (reasons).
func TestUnusedResult(t *testing.T) {
	dir, err := filepath.Abs("testdata/unusedresult")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"declarations", "functions", "casts", "builtins", "own", "reasons"} {
		data, err := os.ReadFile(filepath.Join(dir, name+".warnings"))
		if err != nil {
			t.Fatal(err)
		}
		for _, cc := range unusedCompilers(t) {
			got := strings.Join(unusedWarnings(t, cc, dir, name+".c"), "\n")
			if want := strings.TrimSpace(string(data)); got != want {
				t.Errorf("%s %s: %s", filepath.Base(cc), name, firstDifference(got, want))
			}
		}
	}
}

// TestUnusedResultSyntaxOnly: warn_unused_result is found when a function is
// compiled, so not with -fsyntax-only; nodiscard is found all the same.
func TestUnusedResultSyntaxOnly(t *testing.T) {
	dir := tree(t, map[string]string{
		"a.c": "[[nodiscard]] int n(void); [[gnu::warn_unused_result]] int w(void);\nvoid f(void) { n(); w(); }\n"})
	want := []string{"2: ignoring return value of 'n', declared with attribute 'nodiscard'"}
	for _, cc := range unusedCompilers(t) {
		if got := unusedWarnings(t, cc, dir, "a.c", "-fsyntax-only"); !slices.Equal(got, want) {
			t.Errorf("%s: %q", filepath.Base(cc), got)
		}
	}
}
