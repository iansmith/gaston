package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// muslFPTests are freestanding musl-mode programs that print values and
// exception flags. gcc -frounding-math wrote testdata/musl_arch/<name>.want
// from the same source, and the test repeats that where it can.
var muslFPTests = []string{
	"fp_compare",
	"fp_flags",
	"fp_classify",
	"fp_minmax",
}

func TestMuslFP(t *testing.T) {
	requireProgRunner(t)
	for _, name := range muslFPTests {
		t.Run(name, func(t *testing.T) {
			want, err := os.ReadFile("testdata/musl_arch/" + name + ".want")
			if err != nil {
				t.Fatal(err)
			}
			if gcc, err := exec.LookPath("gcc"); err == nil && runsNatively() {
				ref := filepath.Join(t.TempDir(), "ref")
				if out, err := exec.Command(gcc, "-O0", "-frounding-math", "-w", "-DHOSTED", "-o", ref,
					"testdata/musl_arch/"+name+".c", "-lm").CombinedOutput(); err != nil {
					t.Fatalf("gcc: %v\n%s", err, out)
				}
				if out, err := exec.Command(ref).Output(); err != nil || string(out) != string(want) {
					t.Errorf("%s.want is not what the host prints (%v):\n%s", name, err, out)
				}
			}
			out, err := progCmd(linkMuslArch(t, compileMuslArch(t, name))).Output()
			if err != nil || string(out) != string(want) {
				t.Errorf("%v, got:\n%swant:\n%s", err, out, want)
			}
		})
	}
}

func TestFPBuiltinErrors(t *testing.T) {
	checkRejected(t, []rejectedProgram{
		{"double d = __builtin_inf(1);", "'__builtin_inf' expects 0 args, got 1"},
		{"double d = __builtin_nan();", "'__builtin_nan' expects 1 args, got 0"},
		{"double d = __builtin_nan(\"x\");", "not a string literal holding a number"},
		{"double f(const char *s) { return __builtin_nan(s); }", "not a string literal holding a number"},
	})
}
