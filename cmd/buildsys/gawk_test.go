package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// The check step of the gawk package takes the names of the tests from gawk's
// makefile and the result of each from what "make check" printed and left.
func TestGawkCheckStep(t *testing.T) {
	for _, tool := range []string{"sh", "make", "grep"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("no %s", tool)
		}
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	if err := os.Mkdir(filepath.Join(src, "test"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"Makefile": "check:\n\t$(MAKE) -C test check\n",
		// sort and sortu: a name that is part of another. space fails.
		"test/Makefile": `BASIC_TESTS = addcomma sort
UNIX_TESTS = space
GAWK_EXT_TESTS = sortu
SHLIB_TESTS = fork
MACHINE_TESTS = double1
check:
	@echo addcomma
	@echo sortu
	@echo space
	@echo wrong > _space
	@echo "shlib tests not supported on this system"
	@echo double1
	@exit 1
`,
	} {
		if err := os.WriteFile(filepath.Join(src, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := &config{root: root, dir: t.TempDir(), timeout: time.Minute, jobs: 2}
	if err := os.MkdirAll(filepath.Join(cfg.dir, "log"), 0o755); err != nil {
		t.Fatal(err)
	}
	steps := gawkPackage().steps
	got := cfg.build(src, pkg{name: "gawk", steps: steps[len(steps)-1:]})
	want := []result{{"gawk", "check", pass}, {"gawk", "check:addcomma", pass}, {"gawk", "check:double1", pass},
		{"gawk", "check:fork", "SKIP"}, {"gawk", "check:sort", "SKIP"}, {"gawk", "check:sortu", pass}, {"gawk", "check:space", failed}}
	if !slices.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}
