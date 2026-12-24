package main

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// TestConstructors: functions with the attribute run before main or at exit, in
// the order gcc's do, with the host's linker and C library and with gaston's
// linker and either runtime.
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

	// The default runtime runs them too (initfini.go). libc/exit.c is the
	// exit of its archive; the one compiled here is the source's also when
	// the tracked archive is older.
	exit, pico := filepath.Join(dir, "exit.o"), filepath.Join(dir, "pico")
	if err := compileObjPath("libc/exit.c", exit, nil); err != nil {
		t.Fatal(err)
	}
	if err := link(pico, append(objs[:2:2], exit, buildLibgastonc(t))); err != nil {
		t.Fatal(err)
	}
	if got := runOutput(t, pico); got != want {
		t.Errorf("linked with the default runtime: got\n%swant\n%s", got, want)
	}

	if got := runOutput(t, linkMusl(t, objs...)); got != want {
		t.Errorf("linked with musl: got\n%swant\n%s", got, want)
	}
}
