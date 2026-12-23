package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoStdInc: with -nostdinc only the caller's include paths supply headers,
// so a header the tree lacks is an error rather than a gaston stub.
func TestNoStdInc(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "own.h"), []byte("int from_own_h;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// stdatomic.h is only a built-in; stdarg.h is both a built-in and in libc/.
	for _, header := range []string{"stdatomic.h", "stdarg.h"} {
		src := "#include <" + header + ">\n"
		if _, err := newPreprocessor([]string{dir}, nil).Preprocess(src, "a.c"); err != nil {
			t.Errorf("%s without -nostdinc: %v", header, err)
		}
		if _, err := newPreprocessorStdInc([]string{dir}, nil, true).Preprocess(src, "a.c"); err == nil {
			t.Errorf("%s resolved despite -nostdinc", header)
		}
	}

	src := "#include <own.h>\n#if __has_include(<stdatomic.h>)\nint has_builtin;\n#endif\n"
	out, err := newPreprocessorStdInc([]string{dir}, nil, true).Preprocess(src, "a.c")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "from_own_h") {
		t.Errorf("header on an -I path not included:\n%s", out)
	}
	if strings.Contains(out, "has_builtin") {
		t.Errorf("__has_include found a built-in header despite -nostdinc:\n%s", out)
	}
}

// TestNoStdIncFlag checks that the command accepts -nostdinc and applies it.
func TestNoStdIncFlag(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "gaston")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Skipf("cannot build gaston: %v\n%s", err, out)
	}
	src := filepath.Join(dir, "a.c")
	if err := os.WriteFile(src, []byte("#include <stdarg.h>\nint x;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	obj := filepath.Join(dir, "a.o")
	if out, err := exec.Command(bin, "-c", "-o", obj, src).CombinedOutput(); err != nil {
		t.Fatalf("without -nostdinc: %v\n%s", err, out)
	}
	out, err := exec.Command(bin, "-nostdinc", "-c", "-o", obj, src).CombinedOutput()
	if err == nil || !strings.Contains(string(out), "stdarg.h") {
		t.Errorf("with -nostdinc: err=%v output=%s, want a missing stdarg.h error", err, out)
	}
}
