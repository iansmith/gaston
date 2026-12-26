package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// The test step of the perl package lets Perl's harness list its test files and
// run them, and says of each what the harness said; one that the harness does
// not mention fails.
func TestPerlTestStep(t *testing.T) {
	for _, tool := range []string{"sh", "awk", "make"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("no %s", tool)
		}
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	write := func(name, text string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(src, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(src, name), []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	write("t/perl", `#!/bin/sh
test "$*" = "harness --dumptests" || exit 2
printf '%s\n' cpan/A/t/a.t dist/B/t/b.t ext/C/t/c.t lib/D.t t/base/cond.t t/io/fs.t t/op/lost.t t/op/lc.t t/op/sig.t t/re/todo.t
`, 0o755)
	write("harness", `base/cond.t ............ ok
Odd warning of a test: op/lc.t ................ ok
../lib/D.t ............. skipped: (no reason given)
../cpan/A/t/a.t ........ skipped: no threads
../dist/B/t/b.t ........ 
Failed 2/14 subtests 
	(less 1 skipped subtest: 11 okay)
io/fs.t ................ Dubious, test returned 1 (wstat 256, 0x100)
re/todo.t .............. ok
op/sig.t ............... No subtests run 
../ext/C/t/c.t ......... ok

Test Summary Report
-------------------
io/fs.t              (Wstat: 256 (exited 1) Tests: 9 Failed: 1)
re/todo.t            (Wstat: 0 Tests: 31 Failed: 0)
  TODO passed:   4
Result: FAIL
`, 0o644)
	write("Makefile", "test_prep:\n\ntest_harness_notty: test_prep\n\ttest \"$$TEST_JOBS\" = 3\n\tcat harness\n\texit 1\n", 0o644)
	cfg := &config{root: root, dir: t.TempDir(), timeout: time.Minute, jobs: 3}
	if err := os.MkdirAll(filepath.Join(cfg.dir, "log"), 0o755); err != nil {
		t.Fatal(err)
	}
	steps := perlPackage().steps
	got := cfg.build(src, pkg{name: "perl", steps: steps[len(steps)-1:]})
	want := []result{{"perl", "test", pass}}
	for _, w := range [][2]string{{"cpan/A/t/a.t", "SKIP"}, {"dist/B/t/b.t", failed}, {"ext/C/t/c.t", pass},
		{"lib/D.t", "SKIP"}, {"t/base/cond.t", pass}, {"t/io/fs.t", failed}, {"t/op/lc.t", pass},
		{"t/op/lost.t", failed}, {"t/op/sig.t", failed}, {"t/re/todo.t", pass}} {
		want = append(want, result{"perl", "test:" + w[0], w[1]})
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}
