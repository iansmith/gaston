package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestConstructors: functions with the attribute run before main or at exit, in
// the order gcc's do, with the host's linker and C library and with gaston's
// linker and musl.
func TestConstructors(t *testing.T) {
	requireInterop(t)
	dir := t.TempDir()
	var srcs, objs []string
	for _, f := range []string{"main", "other"} {
		src, obj := "testdata/ctor/"+f+".c", filepath.Join(dir, f+".o")
		if err := compileObjPath(src, obj, nil); err != nil {
			t.Fatal(err)
		}
		srcs, objs = append(srcs, src), append(objs, obj)
	}
	build := func(name string, inputs []string) string {
		bin := filepath.Join(dir, name)
		if out, err := exec.Command("gcc", append([]string{"-w", "-static", "-o", bin}, inputs...)...).CombinedOutput(); err != nil {
			t.Fatalf("gcc: %v\n%s", err, out)
		}
		return bin
	}
	want := runOutput(t, build("ref", srcs))
	if got := runOutput(t, build("mixed", objs)); got != want {
		t.Errorf("linked by gcc: got\n%swant\n%s", got, want)
	}

	// Nothing would run them in a picolibc program.
	err := link(filepath.Join(dir, "pico"), append(objs[:2:2], buildLibgastonc(t)))
	if err == nil || !strings.Contains(err.Error(), "constructors and destructors") {
		t.Errorf("linked with picolibc: got error %v", err)
	}

	if got := runOutput(t, linkMusl(t, objs...)); got != want {
		t.Errorf("linked with musl: got\n%swant\n%s", got, want)
	}
}
