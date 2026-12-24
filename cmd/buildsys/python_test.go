package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The test step of the python package runs the modules of its slice with
// CPython's own runner and says of each what the runner said; one that the
// runner does not mention fails.
func TestPythonTestStep(t *testing.T) {
	for _, tool := range []string{"sh", "awk"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("no %s", tool)
		}
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	// What the runner prints with -j. All that are not named here pass.
	runner := `#!/bin/sh
test "$1 $2 $3 $4 $5 $6" = "-m test -j3 --timeout 300 -i" || exit 2
echo "== CPython 3.12.7"
n=0
for name; do
	n=$((n + 1))
	case $name in
	test_struct) say="failed (1 error, 2 failures)" ;;
	test_array) say="failed (uncaught exception) -- running (1): test_json (54.2 sec)" ;;
	test_zlib) say="skipped" ;;
	test_math) say="skipped (resource denied)" ;;
	test_cmath) say="worker non-zero exit code (Exit code -11 (SIGSEGV)) -- running (1): test_json (1 min 6 sec)" ;;
	test_re) say="timed out (5 min)" ;;
	test_float) say="passed (43.0 sec) -- running (1): test_json (2 min 17 sec)" ;;
	test_dict) echo "test test_dict failed -- lost"; continue ;;
	test_io) say="ran no tests" ;;
	test_*) say="passed" ;;
	*) continue ;;
	esac
	echo "0:00:41 load avg: 30.25 [ $n/275/11] $name $say"
done
echo "Total tests: run=23,901 failures=13 skipped=1,068"
echo "Result: FAILURE"
exit 2
`
	if err := os.WriteFile(filepath.Join(src, "python"), []byte(runner), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := &config{root: root, dir: t.TempDir(), timeout: time.Minute, jobs: 3}
	if err := os.MkdirAll(filepath.Join(cfg.dir, "log"), 0o755); err != nil {
		t.Fatal(err)
	}
	steps := pythonPackage().steps
	got := cfg.build(src, pkg{name: "python", steps: steps[len(steps)-1:]})
	if len(got) < 100 || got[0] != (result{"python", "test", pass}) {
		t.Fatalf("%d results, the first %v", len(got), got[:min(len(got), 1)])
	}
	want := map[string]string{"test_struct": failed, "test_array": failed, "test_zlib": "SKIP", "test_math": "SKIP",
		"test_cmath": failed, "test_re": failed, "test_dict": failed, "test_io": "SKIP"}
	var names []string
	for _, r := range got[1:] {
		name := strings.TrimPrefix(r.step, "test:")
		names = append(names, name)
		class := want[name]
		delete(want, name)
		if class == "" {
			class = pass
		}
		if r.class != class {
			t.Errorf("%s: %s, want %s", name, r.class, class)
		}
	}
	if len(want) > 0 {
		t.Errorf("not in the slice: %v", want)
	}
	if !slices.IsSorted(names) {
		t.Errorf("the modules are not in order: %v", names)
	}
	// A name with a mistake in it would be a module that fails in both builds.
	tests := filepath.Join(root, sources, pythonPackage().dir, "Lib", "test")
	if _, err := os.Stat(tests); err != nil {
		t.Skip("no source of CPython to look the modules up in")
	}
	for _, name := range names {
		path := filepath.Join(tests, name)
		if _, err := os.Stat(path); err != nil {
			if _, err := os.Stat(path + ".py"); err != nil {
				t.Errorf("%s is not a test of CPython", name)
			}
		}
	}
}
