package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The programs in testdata/layout print sizes, offsets, strides and the bytes
// of objects. Their .want files are the output of the same source compiled by
// gcc, which TestLayoutWant repeats where gcc is available.
var layoutPrograms = []string{"sizes", "strides", "widths", "statics", "bounds", "scalars", "wideint", "bitfields"}

func TestLayout(t *testing.T) {
	requireProgRunner(t)
	for _, name := range layoutPrograms {
		t.Run(name, func(t *testing.T) {
			got := runLayout(t, "testdata/layout/"+name+".c")
			checkLayout(t, "testdata/layout/"+name+".want", got)
		})
	}
}

func TestLayoutWant(t *testing.T) {
	requireInterop(t)
	for _, name := range layoutPrograms {
		t.Run(name, func(t *testing.T) {
			bin := filepath.Join(t.TempDir(), name)
			if out, err := exec.Command("gcc", "-w", "-o", bin, "testdata/layout/"+name+".c").CombinedOutput(); err != nil {
				t.Fatalf("gcc: %v\n%s", err, out)
			}
			got, err := exec.Command(bin).Output()
			if err != nil {
				t.Fatal(err)
			}
			checkLayout(t, "testdata/layout/"+name+".want", string(got))
		})
	}
}

// TestLayoutPageEdge accesses objects next to unmapped memory, so that a load
// or store wider than the object faults.
func TestLayoutPageEdge(t *testing.T) {
	requireInterop(t)
	checkABI(t, "edge", runABI(t, []string{"edge_caller.c", "edge_callee.c"}, []abiCC{abiGaston(), abiGcc("-O2")}))
}

// TestLongDouble64 compiles long_double64.c with and without the switch
// -mlong-double-64, under which long double is double in every respect.
func TestLongDouble64(t *testing.T) {
	requireProgRunner(t)
	const src = "testdata/layout/long_double64.c"
	checkLayout(t, "testdata/layout/long_double128.want", runLayout(t, src))
	useLongDouble64 = true
	defer func() { useLongDouble64 = false }()
	checkLayout(t, "testdata/layout/long_double64.want", runLayout(t, src))
}

// TestLayoutErrors checks that types without a usable size are diagnosed.
func TestLayoutErrors(t *testing.T) {
	for _, tt := range []struct{ name, src, want string }{
		{"aligned", "struct __attribute__((aligned(3))) s { int a; };", "power of two"},
		{"wide_to_char", `char s[] = L"ab";`, "another character type"},
		{"char_to_wide", `unsigned s[] = "ab";`, "another character type"},
		{"incomplete", "int f(void) { return sizeof(struct nowhere); }", "incomplete"},
		{"incomplete_step", "struct nowhere *f(struct nowhere *p) { return p + 1; }", "incomplete"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "t.c")
			if err := os.WriteFile(src, []byte(tt.src), 0o644); err != nil {
				t.Fatal(err)
			}
			if got := compileDiagnostics(t, src); !strings.Contains(got, tt.want) {
				t.Errorf("%q does not mention %q", got, tt.want)
			}
		})
	}
}

// compileDiagnostics compiles a program that must be rejected and returns the
// messages. Syntax errors go to stderr as they are found.
func compileDiagnostics(t *testing.T, src string) string {
	t.Helper()
	log, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	saved := os.Stderr
	os.Stderr = log
	err = compileObjPath(src, src+".o", nil)
	os.Stderr = saved
	if err == nil {
		t.Fatal("compiled without an error")
	}
	diags, rerr := os.ReadFile(log.Name())
	if rerr != nil {
		t.Fatal(rerr)
	}
	return string(diags) + err.Error()
}

func checkLayout(t *testing.T, wantFile, got string) {
	t.Helper()
	want, err := os.ReadFile(wantFile)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func runLayout(t *testing.T, src string) string {
	t.Helper()
	dir, err := os.MkdirTemp(testTmp, "layout-")
	if err != nil {
		t.Fatal(err)
	}
	obj, bin := filepath.Join(dir, "p.o"), filepath.Join(dir, "p")
	if err := compileObjPath(src, obj, nil); err != nil {
		t.Fatalf("compile: %v", err)
	}
	if err := link(bin, []string{obj, buildLibgastonc(t)}); err != nil {
		t.Fatalf("link: %v", err)
	}
	cmd := progCmd(bin)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("run: %v\nstdout: %s", err, out)
	}
	return string(out)
}
