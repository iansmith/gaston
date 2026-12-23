package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// refOutput builds srcs with the host's gcc and returns what the program
// prints. -frounding-math keeps gcc from computing at translation time what
// gaston leaves to the run time (fpconst.go).
func refOutput(t *testing.T, srcs []string, flags ...string) string {
	t.Helper()
	ref := filepath.Join(t.TempDir(), "ref")
	args := append([]string{"-O0", "-frounding-math", "-w", "-o", ref}, flags...)
	if out, err := exec.Command("gcc", append(args, srcs...)...).CombinedOutput(); err != nil {
		t.Fatalf("gcc: %v\n%s", err, out)
	}
	out, err := exec.Command(ref).Output()
	if err != nil {
		t.Fatalf("gcc's program: %v", err)
	}
	return string(out)
}

// gastonOutput compiles srcs, links them with libgastonc.a and returns what the
// program prints.
func gastonOutput(t *testing.T, srcs []string, defines ...string) string {
	t.Helper()
	dir := t.TempDir()
	var inputs []string
	for _, src := range srcs {
		obj := filepath.Join(dir, strings.TrimSuffix(filepath.Base(src), ".c")+".o")
		if err := compileObjPath(src, obj, nil, defines...); err != nil {
			t.Fatalf("compile %s: %v", src, err)
		}
		inputs = append(inputs, obj)
	}
	bin := filepath.Join(dir, "prog")
	if err := link(bin, append(inputs, buildLibgastonc(t))); err != nil {
		t.Fatalf("link: %v", err)
	}
	out, err := progCmd(bin).Output()
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	return string(out)
}

// checkGccProgram requires the program made of srcs to print what wantFile
// holds, which gcc wrote from the same sources. Where the host has a gcc the
// test makes sure of that too.
func checkGccProgram(t *testing.T, wantFile string, srcs ...string) {
	t.Helper()
	requireProgRunner(t)
	want, err := os.ReadFile(wantFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("gcc"); err == nil && runsNatively() {
		if out := refOutput(t, srcs); out != string(want) {
			t.Errorf("%s is not what gcc's program prints:\n%s", wantFile, firstDifference(out, string(want)))
		}
	}
	if out := gastonOutput(t, srcs); out != string(want) {
		t.Errorf("%s:\n%s", srcs[len(srcs)-1], firstDifference(out, string(want)))
	}
}

// firstDifference shows the first line that differs between two outputs.
func firstDifference(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := 0; i < len(g) || i < len(w); i++ {
		var gl, wl string
		if i < len(g) {
			gl = g[i]
		}
		if i < len(w) {
			wl = w[i]
		}
		if gl != wl {
			return fmt.Sprintf("line %d:\n\tgot  %s\n\twant %s", i+1, gl, wl)
		}
	}
	return "no difference"
}

// TestFPFoldNaN: the NaNs of a static initializer are gcc's.
func TestFPFoldNaN(t *testing.T) {
	checkGccProgram(t, "testdata/fp_fold_nan.want", "testdata/fp_fold_nan.c")
}

// TestLongDouble64Literal: a constant with the suffix L has the long double of
// the mode.
func TestLongDouble64Literal(t *testing.T) {
	requireProgRunner(t)
	defer func(old bool) { useLongDouble64 = old }(useLongDouble64)
	useLongDouble64 = true
	gastonOutput(t, []string{"testdata/ldouble64_literal.c"})
}

// TestLongDouble64Rank: under -mlong-double-64 double and long double have one
// representation and are still two types, and long double has the higher rank.
func TestLongDouble64Rank(t *testing.T) {
	defer func(old bool) { useLongDouble64 = old }(useLongDouble64)
	useLongDouble64 = true
	checkAccepted(t, []string{
		"#define K(e) _Generic((e), float: 1, double: 2, long double: 3, long long: 4, long: 5)\n" +
			"long double ld; double d; float f; long l; long long ll;\n" +
			"#define A(n, e, k) int a##n[K(e) == k ? 1 : -1]\n" +
			"A(1, ld, 3); A(2, d, 2); A(3, 1.0L, 3); A(4, 1.0, 2); A(5, ld + d, 3); A(6, d + ld, 3);\n" +
			"A(7, d + f, 2); A(8, -ld, 3); A(9, 1 ? d : ld, 3); A(10, ld * l, 3); A(11, d * l, 2);\n" +
			"A(12, f + ld, 3); A(13, +d, 2); A(14, (double)ld, 2); A(15, (long double)d, 3);\n" +
			"A(16, d + ll, 2); A(17, ll + d, 2); A(18, ld + ll, 3); A(19, ll + l, 4); A(20, 1 ? ll : d, 2);\n" +
			"A(21, f + ll, 1); A(22, ld += d, 3); A(23, d += ld, 2); A(24, ld++, 3);\n" +
			"int b[_Generic(&ld, double *: -1, long double *: 1)];",
	})
}
