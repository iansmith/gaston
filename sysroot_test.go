package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gaston/internal/muslsrc"
)

// TestMuslSysroot checks that gaston -musl needs nothing but an installed
// sysroot: its headers, start-up file and library are found beside the
// executable, by --sysroot and by $GASTON_SYSROOT.
func TestMuslSysroot(t *testing.T) {
	lib := requireMusl(t)
	requireProgRunner(t)
	root := t.TempDir()
	start, err := os.ReadFile(lib.crt1)
	if err != nil {
		t.Fatal(err)
	}
	crt1 := filepath.Join(t.TempDir(), "crt1.o")
	if err := os.WriteFile(crt1, start, 0o644); err != nil {
		t.Fatal(err)
	}
	sysroot := filepath.Join(root, "musl-sysroot")
	install := func() error {
		return muslsrc.Install(sysroot, "musl", "third-party/musl/overlay", muslsrc.Built{Archive: lib.archive, CRT: []string{crt1}})
	}
	// Installing again replaces what is there.
	for range 2 {
		if err := install(); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"include/stdio.h", "include/bits/float.h", "include/sys/types.h",
		"lib/gaston/include/stdatomic.h", "lib/crt1.o", "lib/libc.a", "lib/libm.a", "lib/libpthread.a"} {
		if _, err := os.Stat(filepath.Join(sysroot, name)); err != nil {
			t.Error(err)
		}
	}

	// The executable beside the sysroot, and one that has none near it.
	built, err := os.ReadFile(driverBin(t))
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "gaston")
	if err := os.WriteFile(bin, built, 0o755); err != nil {
		t.Fatal(err)
	}
	away := driverBin(t)

	dir := tree(t, map[string]string{
		"hello.c": `#include <math.h>
#include <pthread.h>
#include <stdatomic.h>
#include <stdio.h>
static void *thread(void *p) { return p; }
int main(void) {
    pthread_t h;
    void *r;
    atomic_int n = 1;
    pthread_create(&h, 0, thread, &n);
    pthread_join(h, &r);
    printf("%.3f %zu %d\n", sqrt(2.0), sizeof(long double), atomic_load((atomic_int *)r));
    return 0;
}
`,
		"main.c":     "#include <stdio.h>\nconst char *who(void);\nint main(void) { printf(\"hello %s\\n\", who()); return 0; }\n",
		"who.c":      "const char *who(void) { return \"world\"; }\n",
		"conftest.c": "#include <stdio.h>\nint main(void) { FILE *f = stdout; return !f; }\n",
		"own.c":      "long write(int, const void *, unsigned long);\nvoid _exit(int);\nvoid _start(void) { write(1, \"own\\n\", 4); _exit(0); }\n",
	})
	check := func(cc string, want string, args ...string) {
		t.Helper()
		if got := runIn(t, dir, cc, args...); got.status != 0 {
			t.Errorf("%v: %s", args, got.stderr)
			return
		}
		out, err := progCmd(filepath.Join(dir, "p")).Output()
		if err != nil || string(out) != want {
			t.Errorf("%v: printed %q, %v; want %q", args, out, err, want)
		}
	}
	const hello = "1.414 16 1\n"
	check(bin, hello, "-musl", "hello.c", "-o", "p", "-lm", "-lpthread")
	check(away, hello, "--sysroot="+sysroot, "-musl", "hello.c", "-o", "p")
	check(away, hello, "--sysroot", sysroot, "-musl", "-static", "hello.c", "-o", "p", "-lc")
	for _, args := range [][]string{{"-c", "main.c"}, {"-c", "who.c"}} {
		if got := runIn(t, dir, bin, append([]string{"-musl"}, args...)...); got.status != 0 {
			t.Fatalf("%v: %s", args, got.stderr)
		}
	}
	check(bin, "hello world\n", "-musl", "main.o", "who.o", "-o", "p")
	check(bin, "", "-musl", "conftest.c", "-o", "p")
	check(bin, "own\n", "-musl", "-nostartfiles", "own.c", "-o", "p")
	// A command that names the start-up file and the library, as gaston's
	// harnesses do, gets no second one.
	check(bin, "hello world\n", "-musl", "-link", filepath.Join(sysroot, "lib", "crt1.o"), "main.o", "who.o",
		filepath.Join(sysroot, "lib", "libc.a"), "-o", "p")

	// -nostdinc and -nostdlib take the sysroot's parts away again.
	if got := runIn(t, dir, bin, "-musl", "-nostdinc", "-c", "conftest.c"); got.status == 0 {
		t.Error("-nostdinc: <stdio.h> was found")
	}
	if got := runIn(t, dir, bin, "-musl", "-nostdlib", "main.o", "who.o", "-o", "n"); got.status == 0 ||
		!strings.Contains(got.stderr, "printf") {
		t.Errorf("-nostdlib: status %d: %s", got.status, got.stderr)
	}
	if got := runIn(t, dir, bin, "-musl", "-M", "conftest.c"); !strings.Contains(got.stdout, filepath.Join("include", "stdio.h")) {
		t.Errorf("-M: %s%s", got.stdout, got.stderr)
	}
	if got := runIn(t, dir, bin, "-musl", "-print-file-name=libc.a"); !strings.HasSuffix(words(got.stdout), "musl-sysroot/lib/libc.a") {
		t.Errorf("-print-file-name=libc.a: %q", got.stdout)
	}

	// $GASTON_SYSROOT, and what is said when there is no sysroot.
	t.Setenv(sysrootEnv, sysroot)
	check(away, hello, "-musl", "hello.c", "-o", "p")
	t.Setenv(sysrootEnv, filepath.Join(root, "nothing"))
	if got := runIn(t, dir, bin, "-musl", "hello.c"); got.status == 0 || !strings.Contains(got.stderr, "nothing (of $GASTON_SYSROOT)") {
		t.Errorf("a wrong $GASTON_SYSROOT: status %d: %s", got.status, got.stderr)
	}
	t.Setenv(sysrootEnv, "")
	if got := runIn(t, dir, away, "-musl", "hello.c"); got.status == 0 || !strings.Contains(got.stderr, "musl-sysroot") {
		t.Errorf("no sysroot: status %d: %s", got.status, got.stderr)
	}

	// A directory that Install did not make is left alone.
	sysroot = dir
	if err := install(); err == nil {
		t.Error("Install replaced a directory that is no sysroot")
	}
}
