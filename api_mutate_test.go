package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestMutatedHeaderChecks: gaston and gcc agree on a sample of the changed
// header checks of libc-test (cmd/apimutate; without -sample it makes all).
func TestMutatedHeaderChecks(t *testing.T) {
	for _, needed := range []string{"build/musl-ref/sysroot/bin/musl-gcc", "libc-test/src/api", "musl/include"} {
		if _, err := os.Stat(needed); err != nil {
			t.Skipf("needs the musl tree and the reference build (third-party/musl): %v", err)
		}
	}
	bin := filepath.Join(t.TempDir(), "gaston")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if out, err := exec.Command("go", "run", "./cmd/apimutate", "-gaston", bin, "-sample", "500").CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
}
