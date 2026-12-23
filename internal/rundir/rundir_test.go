package rundir

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRunDirs(t *testing.T) {
	build, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := New(build, true); err == nil {
		t.Error("-no-build without a previous run succeeded")
	}
	open := func(reuse bool) (string, *os.File) {
		t.Helper()
		dir, held, err := New(build, reuse)
		if err != nil {
			t.Fatal(err)
		}
		return dir, held
	}
	finish := func(dir string, held *os.File) {
		t.Helper()
		if err := Publish(build, dir); err != nil {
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
		if err := ReplaceFile(path, []byte(text)); err != nil {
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

func TestPublishEntry(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	write := func(path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("new"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(from, "obj", "a.o"))
	write(filepath.Join(to, "obj", "stale.o"))
	write(filepath.Join(to, "gone.o"))
	for _, name := range []string{"obj", "gone.o"} {
		if err := PublishEntry(from, to, name); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := filepath.Glob(filepath.Join(to, "*", "*")); len(got) != 1 || filepath.Base(got[0]) != "a.o" {
		t.Errorf("published %v", got)
	}
	if _, err := os.Stat(filepath.Join(to, "gone.o")); !os.IsNotExist(err) {
		t.Errorf("stale file kept: %v", err)
	}
}

// TestExclusiveInsideHeldRun: a run that holds its directory can publish into
// it under Exclusive, as cmd/conformance -libc musl does through cmd/muslbuild.
// With one lock file for both, this waited forever.
func TestExclusiveInsideHeldRun(t *testing.T) {
	build := t.TempDir()
	dir, held, err := New(build, false)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	done := make(chan error, 1)
	go func() { done <- Exclusive(dir, func() error { return nil }) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Exclusive waits for the lock that holds the run directory")
	}
}
