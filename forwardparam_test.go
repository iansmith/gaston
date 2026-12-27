package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestForwardParams: a parameter list may declare parameters in front of their
// places (GNU C), "(int n; int a[n], int n)", and a parameter hides a typedef
// name from there on. testdata/forwardparam/run.c prints what gcc's program
// prints, and forms.txt has declarations with what the compiler says of each,
// nothing or an error; with GASTON_CHECK_GCC gcc has to take the same ones.
func TestForwardParams(t *testing.T) {
	sameAsGcc(t, "testdata/forwardparam/run.c")
	data, err := os.ReadFile("testdata/forwardparam/forms.txt")
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "a.c")
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line[0] == '#' {
			continue
		}
		code, want, _ := strings.Cut(line, " // ")
		if err := os.WriteFile(src, []byte(code+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if r := runIn(t, ".", driverBin(t), "-w", "-c", "-o", os.DevNull, src); (r.status == 0) != (want == "") || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: exit %d, %s", line, r.status, r.stderr)
		}
		if checkGcc() {
			if r := runIn(t, ".", "gcc", "-w", "-c", "-o", os.DevNull, src); (r.status == 0) != (want == "") {
				t.Errorf("gcc: %s: exit %d, %s", line, r.status, r.stderr)
			}
		}
	}
}

// TestAttributeSyntax: the list in an attribute is checked wherever the
// attribute is, also where gaston has no use for it.
func TestAttributeSyntax(t *testing.T) {
	src := filepath.Join(t.TempDir(), "a.c")
	for _, tt := range []struct {
		code string
		ok   bool
	}{
		{"int f(int a) { __attribute__((alias( ) int h(int))); return a; }", false},
		{"void f(void) { __attribute__((nosuch( ) x)); }", false},
		{"void f(void) { __attribute__((nosuch(1, (2), \")\"), unused,, cold())); }", true},
		{"void f(int c) { if (c) __attribute__((nosuch( ) x)); }", false},
		{"void f(int c) { if (c) __attribute__((unused)) __attribute__((nosuch x)); }", false},
		{"void f(int c) { if (c) __attribute__((unused)) __attribute__((nosuch)); }", true},
		{"void f(int c) { l: __attribute__((nosuch x)); }", false},
		{"void f(int c) { switch (c) { case 1: c = 2; __attribute__((fallthrough x)); case 2:; } }", false},
		{"void f(int c) { switch (c) { case 1: c = 2; __attribute__((fallthrough)); case 2:; } }", true},
		{"struct s { int a; } v; struct __attribute__((nosuch x)) s w;", false},
		{"void g(int a[__attribute__((nosuch x)) 3]);", false},
		{"void g(int a[__attribute__((nosuch)) 3]);", true},
		{"__attribute__((nosuch x));", false},
		{"int v __attribute__((unused)x);", false},
		{"int v __attribute__((,)), w __attribute__(());", true},
	} {
		if err := os.WriteFile(src, []byte(tt.code+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if r := runIn(t, ".", driverBin(t), "-w", "-c", "-o", os.DevNull, src); (r.status == 0) != tt.ok || !tt.ok && strings.Count(r.stderr, "malformed __attribute__") != 1 {
			t.Errorf("%s: exit %d, %s", tt.code, r.status, r.stderr)
		}
		if checkGcc() {
			if r := runIn(t, ".", "gcc", "-w", "-c", "-o", os.DevNull, src); (r.status == 0) != tt.ok {
				t.Errorf("gcc: %s: exit %d, %s", tt.code, r.status, r.stderr)
			}
		}
	}
}
