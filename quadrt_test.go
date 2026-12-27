package main

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// TestQuadRoutinesAssemble compares the words of every routine with those of
// GNU as, and the symbols it branches to with the list that the linker selects
// by.
func TestQuadRoutinesAssemble(t *testing.T) {
	dir := t.TempDir()
	known := map[string]bool{}
	for _, p := range quadRoutines() {
		if known[p.name] {
			t.Errorf("%s: twice in the table", p.name)
		}
		known[p.name] = true
	}
	for _, p := range quadRoutines() {
		block := assemble(quadText(p.text))
		var refs []string
		for _, r := range block.refs {
			if !slices.Contains(refs, r.name) {
				refs = append(refs, r.name)
			}
			if !known[r.name] {
				t.Errorf("%s: no routine %s", p.name, r.name)
			}
		}
		want := slices.Clone(p.refs)
		slices.Sort(refs)
		slices.Sort(want)
		if !slices.Equal(refs, want) {
			t.Errorf("%s: branches to %q, the table has %q", p.name, refs, want)
		}
		src, obj, bin := filepath.Join(dir, "r.s"), filepath.Join(dir, "r.o"), filepath.Join(dir, "r.bin")
		if err := os.WriteFile(src, []byte(quadText(p.text)), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := exec.LookPath("as"); err != nil {
			continue
		}
		if out, err := exec.Command("as", "-o", obj, src).CombinedOutput(); err != nil {
			t.Errorf("%s: as: %v\n%s", p.name, err, out)
			continue
		}
		if out, err := exec.Command("objcopy", "-O", "binary", "-j", ".text", obj, bin).CombinedOutput(); err != nil {
			t.Fatalf("objcopy: %v\n%s", err, out)
		}
		code, err := os.ReadFile(bin)
		if err != nil {
			t.Fatal(err)
		}
		if len(code) != 4*len(block.words) {
			t.Errorf("%s: %d words, as has %d", p.name, len(block.words), len(code)/4)
			continue
		}
		for i, w := range block.words {
			if g := binary.LittleEndian.Uint32(code[4*i:]); g != w {
				t.Errorf("%s+%#x: %08x, as has %08x", p.name, 4*i, w, g)
			}
		}
	}
}

// TestQuadRoutines compares every routine with libgcc's, in a program that has
// both: testdata/quadrt.c. TestQuadRoutinesAssemble shows that the code from as
// is that of the linker. GASTON_QUAD_RANDOM is the number of random operands for
// each routine and rounding mode, and GASTON_QUAD_SEED varies them.
func TestQuadRoutines(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil || runtime.GOARCH != "arm64" {
		t.Skip("needs gcc for this machine")
	}
	dir := t.TempDir()
	args := []string{"-O1", "-frounding-math", "-w", "-o", filepath.Join(dir, "quadrt"), filepath.Join("testdata", "quadrt.c")}
	for _, p := range quadRoutines() {
		text := quadText(p.text)
		for _, ref := range p.refs {
			text = regexp.MustCompile(`\b`+ref+`\b`).ReplaceAllString(text, "g"+ref)
		}
		src := filepath.Join(dir, p.name+".s")
		text = fmt.Sprintf("\t.globl g%s\ng%[1]s:\n%s\t.section .note.GNU-stack,\"\"\n", p.name, text)
		if err := os.WriteFile(src, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		args = append(args, src)
	}
	if out, err := exec.Command(gcc, args...).CombinedOutput(); err != nil {
		t.Fatalf("gcc: %v\n%s", err, out)
	}
	random := cmp.Or(os.Getenv("GASTON_QUAD_RANDOM"), "3000")
	out, err := exec.Command(filepath.Join(dir, "quadrt"), random, cmp.Or(os.Getenv("GASTON_QUAD_SEED"), "1")).CombinedOutput()
	if err != nil {
		t.Errorf("%v\n%s", err, out)
	}
	t.Logf("%s", out)
}

// TestQuadSelection: the linker adds what a program refers to and does not
// define, with the shared parts of it, and nothing else.
func TestQuadSelection(t *testing.T) {
	bin := driverBin(t)
	for _, tt := range []struct{ src, routines string }{
		{"long double f(long double a) { return -a; }", ""},
		{"int f(long double a, long double b) { return a == b; }", "__gaston_tfcmp __eqtf2"},
		{"long double f(int a) { return a; }", "__floatditf __floatsitf"},
		{"long double f(int a) { return a; }\nlong double __floatditf(long a) { return 0; }", "__floatsitf"},
		{"long double f(int a) { return a; }\nlong double __floatsitf(int a) { return 0; }", ""},
		{"long double f(long double a) { return a + 1; }",
			"__gaston_tfpack __gaston_tfnan __gaston_tfinvalid __gaston_tfadd __addtf3"},
	} {
		dir := tree(t, map[string]string{"p.c": tt.src + "\n"})
		if got := runIn(t, dir, bin, "-musl", "-nostdinc", "-c", "p.c", "-o", "p.o"); got.status != 0 {
			t.Fatalf("%s: %s", tt.src, got.stderr)
		}
		data, err := os.ReadFile(filepath.Join(dir, "p.o"))
		if err != nil {
			t.Fatal(err)
		}
		obj, err := loadObjFromBytes("p.o", data)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, p := range selectHelpers([]*objFile{obj}).routines {
			names = append(names, p.name)
		}
		if got := strings.Join(names, " "); got != tt.routines {
			t.Errorf("%s: routines %q, want %q", tt.src, got, tt.routines)
		}
	}
}

// TestQuadLinks: a program of long double arithmetic has its routines in every
// link mode, from objects of gaston and of gcc, and a definition of the
// program's own comes before the linker's.
func TestQuadLinks(t *testing.T) {
	if !runsNatively() {
		t.Skip("the programs run on a linux/arm64 host")
	}
	bin := driverBin(t)
	const work = `
long double quad_step(long double s, int i) { return s + 1 / (long double)i; }
int quad_work(void) {
    long double s = 0;
    _Complex long double z = 1;
    for (int i = 1; i <= 40; i++) { s = quad_step(s, i); z = z * 1.5Li / (1 + 0.25Li); }
    union { long double v; unsigned long w[2]; } u = { .v = s + __real__ z };
    return u.w[0] == LOW && u.w[1] == HIGH ? 42 : 1;
}
`
	dir := tree(t, map[string]string{
		"work.c":  work,
		"start.c": "int quad_work(void);\nlong __syscall1(long n, long a);\nvoid _start(void) { __syscall1(93, quad_work()); }\n",
		"main.c":  "int quad_work(void);\nint main(void) { return quad_work(); }\n",
		"own.c":   "long double __addtf3(long double a, long double b);\nlong double __addtf3(long double a, long double b) { return 7; }\nlong double x = 1;\nlong __syscall1(long n, long a);\nvoid _start(void) { __syscall1(93, (int)(x + x)); }\n",
	})
	run := func(name string, want int) {
		t.Helper()
		if got := runIn(t, dir, filepath.Join(dir, name)); got.status != want {
			t.Errorf("%s: status %d, want %d\n%s", name, got.status, want, got.stderr)
		}
	}
	must := func(tool string, args ...string) bool {
		t.Helper()
		got := runIn(t, dir, tool, args...)
		if got.status != 0 {
			t.Errorf("%s %q: %s", tool, args, got.stderr)
		}
		return got.status == 0
	}
	// The bits of the result are those that gcc and libgcc compute.
	words := []string{"-DLOW=0xbe86d25d396ab7c0", "-DHIGH=0xc01475b00dd23f88"}
	if must(bin, append(words, "-musl", "-nostdinc", "-nostdlib", "-o", "a", "work.c", "start.c")...) {
		run("a", 42)
	}
	if must(bin, "-musl", "-nostdinc", "-nostdlib", "-o", "own", "own.c") {
		run("own", 7)
	}
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		return
	}
	must(gcc, append(words, "-O1", "-c", "-o", "gcc.o", "work.c")...)
	must(bin, "-musl", "-nostdinc", "-c", "-o", "start.o", "start.c")
	if must(bin, "-musl", "-nostdlib", "-o", "b", "gcc.o", "start.o") {
		run("b", 42)
	}
	if must(bin, "-o", "c", "gcc.o", "main.c") { // the default runtime
		run("c", 42)
	}
	must(gcc, "-c", "-o", "main.o", "main.c")
	must(bin, append(words, "-musl", "-nostdinc", "-c", "-o", "work.o", "work.c")...)
	if must(gcc, "-o", "d", "main.o", "work.o") { // gaston's object with libgcc
		run("d", 42)
	}
}

// TestQuadPrograms runs the programs of testdata/quad with the musl that gaston
// builds; what they print is what gcc and its musl give.
func TestQuadPrograms(t *testing.T) {
	requireProgRunner(t)
	for _, name := range []string{"builtins", "constants", "language", "library"} {
		t.Run(name, func(t *testing.T) {
			got := runOutput(t, linkMusl(t, compileForMusl(t, "testdata/quad/"+name+".c")))
			data, err := os.ReadFile("testdata/quad/" + name + ".want")
			if err != nil {
				t.Fatal(err)
			}
			want := strings.Split(string(data), "\n")
			for i, line := range strings.Split(got, "\n") {
				if i >= len(want) || line != want[i] {
					t.Fatalf("line %d: %q, want %q", i+1, line, want[min(i, len(want)-1)])
				}
			}
			if n := strings.Count(got, "\n"); n != len(want)-1 {
				t.Errorf("%d lines, want %d", n, len(want)-1)
			}
		})
	}
}
