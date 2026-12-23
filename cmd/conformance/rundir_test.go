package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRunDirs(t *testing.T) {
	build, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := runDir(build, true); err == nil {
		t.Error("-no-build without a previous run succeeded")
	}
	open := func(reuse bool) (string, *os.File) {
		t.Helper()
		dir, held, err := runDir(build, reuse)
		if err != nil {
			t.Fatal(err)
		}
		return dir, held
	}
	finish := func(dir string, held *os.File) {
		t.Helper()
		if err := publish(build, dir); err != nil {
			t.Fatal(err)
		}
		held.Close()
	}
	want := func(when string, dirs ...string) {
		t.Helper()
		got, _ := filepath.Glob(filepath.Join(build, "run.*"))
		if len(got) != len(dirs) {
			t.Errorf("%s: have %v, want %v", when, got, dirs)
		}
		for _, d := range dirs {
			if _, err := os.Stat(d); err != nil {
				t.Errorf("%s: %v", when, err)
			}
		}
	}

	a, heldA := open(false)
	b, heldB := open(false)
	if a == b {
		t.Fatalf("two runs share %s", a)
	}
	finish(a, heldA)
	want("a finished, b still runs", a, b)

	reused, heldReused := open(true)
	if reused != a {
		t.Errorf("-no-build uses %s, want %s", reused, a)
	}
	finish(b, heldB)
	want("b finished, -no-build still uses a", a, b)
	heldReused.Close()

	c, heldC := open(false)
	finish(c, heldC)
	want("everybody finished", c)
}

func TestReplaceFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "results.txt")
	for _, text := range []string{"long first version\n", "second\n"} {
		if err := replaceFile(path, []byte(text)); err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != text {
			t.Errorf("got %q, %v, want %q", got, err, text)
		}
	}
	if files, _ := filepath.Glob(path + "*"); len(files) != 1 {
		t.Errorf("left behind: %v", files)
	}
}
