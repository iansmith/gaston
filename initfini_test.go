package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestInitFini: the default runtime runs the constructors and destructors of a
// program as a C library does. testdata/initfini/order.c has them with and
// without priorities in two object files, registers functions with atexit in
// main and in a constructor, and leaves by the return of main, by exit and by
// _Exit: what it prints and its status are those of gcc's program, with the
// default runtime and with musl. bare.c is linked without a C library, and
// preinit.c has an entry in .preinit_array.
func TestInitFini(t *testing.T) {
	requireInterop(t)
	lib := buildLibgastonc(t)
	dir := t.TempDir()
	compile := func(src string) string {
		t.Helper()
		obj := filepath.Join(dir, strings.TrimSuffix(filepath.Base(src), ".c")+".o")
		if err := compileObjPath(src, obj, []string{"third-party/picolibc/output/include"}); err != nil {
			t.Fatal(err)
		}
		return obj
	}
	program := func(name string, inputs ...string) string {
		t.Helper()
		bin := filepath.Join(dir, name)
		if err := link(bin, inputs); err != nil {
			t.Fatal(err)
		}
		return bin
	}
	gcc := func(name string, srcs ...string) string {
		t.Helper()
		bin := filepath.Join(dir, name)
		if r := runIn(t, "", "gcc", append([]string{"-O0", "-w", "-o", bin}, srcs...)...); r.status != 0 {
			t.Fatalf("gcc: %s", r.stderr)
		}
		return bin
	}
	same := func(what, bin, ref string, args ...string) {
		t.Helper()
		got, want := runIn(t, "", bin, args...), runIn(t, "", ref, args...)
		if got.stdout != want.stdout || got.status != want.status {
			t.Errorf("%s %v: status %d, gcc's program %d\n%s", what, args, got.status, want.status, firstDifference(got.stdout, want.stdout))
		}
	}

	// libc/exit.c is the exit of the archive; the one compiled here is the
	// source's also when the tracked archive is older.
	exit := compile("libc/exit.c")
	order, other := "testdata/initfini/order.c", "testdata/initfini/other.c"
	ref := gcc("order.ref", order, other)
	bin := program("order", compile(order), compile(other), exit, lib)
	withMusl := linkMusl(t, compileForMusl(t, order), compileForMusl(t, other))
	for _, how := range []string{"0", "1", "2"} {
		same("order.c", bin, ref, how)
		same("order.c with musl", withMusl, ref, how)
	}
	if out := runIn(t, "", ref, "0").stdout; strings.Count(out, "\n") != 18 {
		t.Errorf("gcc's program prints\n%s", out)
	}

	bare := "testdata/initfini/bare.c"
	same("bare.c", program("bare", compile(bare)), gcc("bare.ref", bare))

	preinit := "testdata/initfini/preinit.c"
	same("preinit.c", program("preinit", compile(preinit), exit, lib), gcc("preinit.ref", preinit))

	// An exit function that does not run the destructors: the program is
	// refused if it has one, since nothing else would run it.
	srcs := tree(t, map[string]string{
		"exit.c":   "void _exit(int);\nvoid exit(int status) { _exit(status); }\n",
		"plain.c":  "int main(void) { return 0; }\n",
		"constr.c": "__attribute__((constructor)) static void c(void) {}\nint main(void) { return 0; }\n",
		"destr.c":  "__attribute__((destructor)) static void d(void) {}\nint main(void) { return 0; }\n",
	})
	ownExit := compile(filepath.Join(srcs, "exit.c"))
	for name, want := range map[string]string{"plain.c": "", "constr.c": "", "destr.c": "nothing runs the destructors in .fini_array: exit, of "} {
		err := link(filepath.Join(dir, "own"), []string{compile(filepath.Join(srcs, name)), ownExit})
		switch {
		case want == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case want != "" && (err == nil || !strings.Contains(err.Error(), want)):
			t.Errorf("%s: got error %v, want %s", name, err, want)
		}
	}
}
