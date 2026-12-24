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

// The test step of the busybox packages turns the lines of BusyBox's testsuite
// into names that are one word and that no two tests share.
func TestBusyboxTestNames(t *testing.T) {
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
	runtest := `#!/bin/sh
cat <<'END'
PASS: cp-a-files
FAIL: sed embedded NUL
PASS: awk -F case 0
PASS: awk -F case 0
SKIPPED: hexdump -R with 4G offset
UNTESTED: gunzip-reads-from-standard-input
PASS: tr [:xdigit:] "ab" #3
1 failure(s) detected; running with -v (verbose) will give more info
END
exit 1
`
	if err := os.MkdirAll(filepath.Join(src, "testsuite"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "testsuite", "runtest"), []byte(runtest), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := &config{root: root, dir: t.TempDir(), timeout: time.Minute}
	if err := os.MkdirAll(filepath.Join(cfg.dir, "log"), 0o755); err != nil {
		t.Fatal(err)
	}
	steps := busybox("busybox").steps
	got := cfg.build(src, pkg{name: "busybox", steps: steps[len(steps)-1:]})
	var lines []string
	for _, r := range got {
		lines = append(lines, r.key()+" "+r.class)
	}
	want := []string{
		"busybox test PASS",
		"busybox test:awk_-F_case_0 PASS",
		"busybox test:awk_-F_case_0~2 PASS",
		"busybox test:cp-a-files PASS",
		"busybox test:gunzip-reads-from-standard-input SKIP",
		"busybox test:hexdump_-R_with_4G_offset SKIP",
		"busybox test:sed_embedded_NUL FAIL",
		"busybox test:tr_:xdigit:_ab_3 PASS",
	}
	if !slices.Equal(lines, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	// Each is a line that the baseline can hold.
	for _, l := range lines {
		if len(strings.Fields(l)) != 3 || strings.Contains(l, "#") {
			t.Errorf("%q is not \"package step CLASS\"", l)
		}
	}
}
