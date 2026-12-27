package main

import (
	"os"
	"sort"
	"strings"
	"testing"
)

// TestMuslLinkerSymbols checks the entries of symbol-differences.txt that
// excuse a symbol missing from the archive because the linker defines it: they
// are the functions of the reference that muslPrims defines, no more and no less.
func TestMuslLinkerSymbols(t *testing.T) {
	read := func(name string) []string {
		t.Helper()
		data, err := os.ReadFile("third-party/musl/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Split(string(data), "\n")
	}
	var excused []string
	under := false
	for _, line := range read("gaston/symbol-differences.txt") {
		if strings.HasPrefix(line, "== ") {
			under = strings.Contains(line, "muslprims.go")
		} else if f := strings.Fields(line); under && len(f) > 1 {
			excused = append(excused, f[1:]...)
		}
	}
	inReference := map[string]bool{}
	for _, line := range read("reference/libc-symbols.txt") {
		if name, typ, _ := strings.Cut(line, " "); typ == "T" { // not weak stubs, _init and _fini
			inReference[name] = true
		}
	}
	var emitted []string
	for _, p := range muslPrims {
		for _, name := range p.routine().symbols() {
			if inReference[name] {
				emitted = append(emitted, name)
			}
		}
	}
	sort.Strings(excused)
	sort.Strings(emitted)
	if got, want := strings.Join(excused, " "), strings.Join(emitted, " "); got != want {
		t.Errorf("symbol-differences.txt lists as defined by the linker\n%s\nthe linker defines\n%s", got, want)
	}
}
