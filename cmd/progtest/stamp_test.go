package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The stamp follows the sources of the compiler and of the library's build,
// and nothing else.
func TestSourceStamp(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stamp := func() string {
		t.Helper()
		s, err := sourceStamp(root)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	write("main.go", "package main\n")
	write("go.mod", "module gaston\n")
	write("libc/fenv.h", "/* fenv */\n")
	write("internal/muslsrc/muslsrc.go", "package muslsrc\n")
	write("cmd/muslbuild/main.go", "package main\n")
	write("third-party/musl/overlay/arch/aarch64/bits/x.h", "/* x */\n")
	base := stamp()
	if base != stamp() {
		t.Error("two stamps of one tree differ")
	}
	for _, same := range []string{"main_test.go", "internal/muslsrc/muslsrc_test.go", "cmd/progtest/main.go",
		"third-party/programs/README.md", "testdata/a.c", "notes.txt", "build/progtest/x.go"} {
		write(same, "anything\n")
		if stamp() != base {
			t.Errorf("%s changed the stamp", same)
		}
	}
	for _, other := range []string{"main.go", "go.mod", "libc/fenv.h", "internal/muslsrc/muslsrc.go",
		"cmd/muslbuild/main.go", "third-party/musl/overlay/arch/aarch64/bits/x.h", "linker.go", "libc/new.h"} {
		before := stamp()
		write(other, "changed "+other+"\n")
		if stamp() == before {
			t.Errorf("%s did not change the stamp", other)
		}
	}
	// A file that moves is another tree, though the bytes are the same.
	before := stamp()
	if err := os.Rename(filepath.Join(root, "linker.go"), filepath.Join(root, "linker2.go")); err != nil {
		t.Fatal(err)
	}
	if stamp() == before {
		t.Error("a renamed file did not change the stamp")
	}
}

// -no-build takes the last run only if its compiler is the tree's: a run that
// panicked or failed after the sources changed has published nothing, and the
// run before it has another compiler.
func TestReusable(t *testing.T) {
	last := t.TempDir()
	if err := reusable(last, "abc"); err == nil || !strings.Contains(err.Error(), "does not say what its gaston was built from") {
		t.Errorf("without a stamp: %v", err)
	}
	if err := writeStamp(last, "abc", "commit 1234567-dirty", time.Date(2026, 12, 24, 1, 2, 3, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if err := reusable(last, "abc"); err != nil {
		t.Errorf("same sources: %v", err)
	}
	err := reusable(last, "abd")
	if err == nil || !strings.Contains(err.Error(), "it is of commit 1234567-dirty, built 2026-12-24 01:02:03 UTC, and the compiler's sources have changed since") {
		t.Errorf("other sources: %v", err)
	}
}

// A program without a setup function is run as it is, not a panic that ends
// the run before it publishes anything.
func TestWorkloadWithoutSetup(t *testing.T) {
	cfg := &config{root: t.TempDir(), timeout: time.Minute}
	r := cfg.workload(program{name: "none"}, false, "", filepath.Join(t.TempDir(), "work"))
	if len(r.steps) != 0 {
		t.Errorf("%d steps", len(r.steps))
	}
}
