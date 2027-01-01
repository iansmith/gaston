package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestCheckSymbols compares a small library with a reference that differs in
// every way the check knows, then explains the differences by rules.
func TestCheckSymbols(t *testing.T) {
	dir := t.TempDir()
	run := func(name string, args ...string) {
		t.Helper()
		if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
	}
	file := func(name, body string) string {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	gaston, archive := filepath.Join(dir, "gaston"), filepath.Join(dir, "lib.a")
	run("go", "build", "-o", gaston, "gaston")
	a := file("a.c", `
static int local(void) { return 1; }
int same(void) { return local(); }
int leaked(void) { return 2; }
extern int other;
int now_strong(void) { return other; }
int array[3], big[4];
const int constant = 5;
__attribute__((weak)) int stand_in(void) { return 0; }
`)
	b := file("b.c", "int stand_in(void) { return 1; }\nint function(void) { return 0; }\n")
	run(gaston, "--target=aarch64-linux-gnu", "-c", "-o", a+".o", a)
	run(gaston, "--target=aarch64-linux-gnu", "-c", "-o", b+".o", b)
	run(gaston, "-ar", "-o", archive, a+".o", b+".o")

	file("libc-symbols.txt", "same T\nnow_strong W\narray B\nbig B\nconstant R\nstand_in T\nstand_in W\nfunction D\nabsent T\nabsent_too T\n")
	file("libc-object-sizes.txt", "array 12\nbig 12\nconstant 4\nfunction 4\n")
	tests := []struct{ rules, want string }{
		{"", `symbols: 4 of the reference's 9 are the same, 0 differ as intended, 6 finding(s)
  FINDING: missing absent: strong function
  FINDING: missing absent_too: strong function
  FINDING: size big: 16 bytes, in the reference 12
  FINDING: definition function: strong function, in the reference strong object
  FINDING: extra leaked: strong function
  FINDING: definition now_strong: strong function, in the reference weak function
`},
		{"# comment\n== one\nmissing absent*\nsize big\n\n== two\ndefinition function now_strong\nextra leaked\n",
			`symbols: 4 of the reference's 9 are the same, 6 differ as intended, 0 finding(s)
     3  one
     3  two
`},
		{"== one\nmissing absent absent_* big\nsize big\ndefinition function now_strong\nextra leaked\n",
			`symbols: 4 of the reference's 9 are the same, 6 differ as intended, 1 finding(s)
     6  one
  FINDING: rule "missing big" explains nothing
`},
	}
	for _, tt := range tests {
		var out strings.Builder
		n, err := checkSymbols(&out, archive, dir, file("rules.txt", tt.rules))
		if err != nil {
			t.Fatal(err)
		}
		if out.String() != tt.want || n != strings.Count(tt.want, "FINDING") {
			t.Errorf("rules %q: %d findings, got\n%swant\n%s", tt.rules, n, out.String(), tt.want)
		}
	}
	for _, bad := range []string{"missing absent\n", "== one\nmissing\n", "== one\nmissing [\n"} {
		if _, err := checkSymbols(&strings.Builder{}, archive, dir, file("rules.txt", bad)); err == nil {
			t.Errorf("rules %q accepted", bad)
		}
	}
}

// TestRepeatedMemberNames: objects of one base name go into the archive under
// names of their own, and an archive that repeats a member name is a finding.
func TestRepeatedMemberNames(t *testing.T) {
	dir := t.TempDir()
	run := func(name string, args ...string) {
		t.Helper()
		if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
	}
	file := func(name, body string) string {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	gaston, archive := filepath.Join(dir, "gaston"), filepath.Join(dir, "lib.a")
	run("go", "build", "-o", gaston, "gaston")
	// Both names are longer than an ar header holds.
	var objs []string
	for _, sub := range []string{"malloc", "mallocng"} {
		src := file(sub+"/a_long_object_name.c", "int in_"+sub+"(void) { return 0; }\n")
		obj := strings.TrimSuffix(src, ".c") + ".o"
		run(gaston, "--target=aarch64-linux-gnu", "-c", "-o", obj, src)
		objs = append(objs, obj)
	}
	file("libc-symbols.txt", "in_malloc T\nin_mallocng T\n")
	file("libc-object-sizes.txt", "")
	check := func(members []string) string {
		t.Helper()
		run(gaston, append([]string{"-ar", "-o", archive}, members...)...)
		var out strings.Builder
		if _, err := checkSymbols(&out, archive, dir, file("rules.txt", "")); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}

	want := "  FINDING: 2 members named a_long_object_name.o\n"
	if got := check(objs); !strings.HasSuffix(got, "1 finding(s)\n"+want) {
		t.Errorf("same names: got\n%s", got)
	}
	named, err := uniqueNames(objs, filepath.Join(dir, "members"))
	if err != nil {
		t.Fatal(err)
	}
	var bases []string
	for _, p := range named {
		bases = append(bases, filepath.Base(p))
	}
	if got := strings.Join(bases, " "); got != "malloc_a_long_object_name.o mallocng_a_long_object_name.o" {
		t.Errorf("member names %q", got)
	}
	if got := check(named); !strings.HasSuffix(got, "0 finding(s)\n") {
		t.Errorf("unique names: got\n%s", got)
	}
}
