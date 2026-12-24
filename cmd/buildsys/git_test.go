package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The test step of the git package runs the unit tests and the scripts of its
// slice, and says of each what its counts say: a script that fails a test, one
// that ends badly after counting none, and one that runs nothing because it
// cannot (git's skip_all).
func TestGitTestStep(t *testing.T) {
	for _, tool := range []string{"sh", "xargs", "sed", "grep"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("no %s", tool)
		}
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	// script writes what a script of git's leaves: its counts, and a status.
	script := func(total, success, failed, broken, status string) string {
		text := "mkdir -p test-results\n"
		if total != "" {
			text += "printf 'total " + total + "\\nsuccess " + success + "\\nfixed 0\\nbroken " + broken + "\\nfailed " + failed +
				"\\n\\n' >test-results/$(basename \"$0\" .sh).counts\n"
		}
		if failed != "0" && failed != "" {
			text += "echo 'not ok 2 - the second'\n"
		}
		return text + "exit " + status + "\n"
	}
	files := map[string]string{
		"t/t0000-basic.sh":            script("5", "4", "0", "1", "0"),
		"t/t0001-init.sh":             script("3", "2", "1", "0", "1"),
		"t/t1509-root-work-tree.sh":   script("0", "0", "0", "0", "0"),
		"t/t1999-crash.sh":            script("", "", "", "", "139"),
		"t/t2010-ends-in-0.sh":        script("2", "1", "0", "0", "0"),
		"t/t2011-not-in-slice.sh":     script("1", "0", "1", "0", "1"),
		"t/t4013-diff-various.sh":     script("7", "7", "0", "0", "0"),
		"t/t8000-not-in-slice.sh":     script("1", "0", "1", "0", "1"),
		"t/unit-tests/bin/t-basic":    "#!/bin/sh\necho 'not ok 1 - on purpose'\nexit 1\n",
		"t/unit-tests/bin/t-strbuf":   "#!/bin/sh\necho 'ok 1 - one'\necho 'ok 2 - two'\n",
		"t/unit-tests/bin/t-broken":   "#!/bin/sh\necho 'ok 1 - one'\necho 'not ok 2 - two'\nexit 1\n",
		"t/trash directory.t0000/x":   "left by an earlier run\n",
		"t/test-results/stale.counts": "total 1\n",
	}
	// The scripts that the step names exist, as they do in git's t/.
	step, err := os.ReadFile(filepath.Join(root, "third-party", "programs", "workloads", "buildsys-git-test.sh"))
	if err != nil {
		t.Fatal(err)
	}
	_, named, ok := strings.Cut(string(step), "\nnamed='")
	named, _, ok2 := strings.Cut(named, "'")
	if !ok || !ok2 || len(strings.Fields(named)) < 10 {
		t.Fatalf("the step names no scripts: %q", named)
	}
	var byName []string
	for _, name := range strings.Fields(named) {
		if _, has := files["t/"+name+".sh"]; !has {
			files["t/"+name+".sh"] = script("1", "1", "0", "0", "0")
			byName = append(byName, "git test:"+name+" PASS")
		}
	}
	for name, text := range files {
		path := filepath.Join(src, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cfg := &config{root: root, dir: t.TempDir(), timeout: time.Minute, jobs: 2}
	if err := os.MkdirAll(filepath.Join(cfg.dir, "log"), 0o755); err != nil {
		t.Fatal(err)
	}
	steps := gitPackage().steps
	got := cfg.build(src, pkg{name: "git", steps: steps[len(steps)-1:]})
	var lines []string
	for _, r := range got {
		lines = append(lines, r.key()+" "+r.class)
	}
	want := []string{
		"git test PASS",
		"git test:t0000-basic PASS",
		"git test:t0001-init FAIL",
		"git test:t1509-root-work-tree SKIP",
		"git test:t1999-crash FAIL",
		"git test:t2010-ends-in-0 PASS",
		"git test:t4013-diff-various PASS",
		"git test:unit-tests/bin/t-broken FAIL",
		"git test:unit-tests/bin/t-strbuf PASS",
	}
	want = append(want, byName...)
	slices.Sort(want)
	if !slices.Equal(lines, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	log, err := os.ReadFile(filepath.Join(cfg.dir, "log", "git-test.log"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		"# t0000-basic: 5 tests, 4 passed, 0 failed, 0 skipped, 1 known breakages, 0 fixed; status 0\n",
		"# t0001-init: 3 tests, 2 passed, 1 failed, 0 skipped, 0 known breakages, 0 fixed; status 1\n#time",
		"#   not ok 2 - the second\n",
		"# t2010-ends-in-0: 2 tests, 1 passed, 0 failed, 1 skipped, 0 known breakages, 0 fixed; status 0\n",
		"# unit-tests/bin/t-strbuf: 2 ok, 0 not ok\n",
		fmt.Sprintf("\n%d scripts\n", 8+len(byName)),
	} {
		if !strings.Contains(string(log), line) {
			t.Errorf("the log has no %q:\n%s", line, log)
		}
	}
	if _, err := os.Stat(filepath.Join(cfg.dir, "git", "t", "trash directory.t0000")); err == nil {
		t.Errorf("the trash directory of an earlier run is still there")
	}
}
