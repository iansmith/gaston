package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCleanup: the programs of testdata/cleanup print what gcc's print:
// scopes.c leaves the scope of variables with a cleanup in every way there is,
// and returns.c returns them and takes them as the value of a statement
// expression. They do the same when every shared frame slot is checked.
func TestCleanup(t *testing.T) {
	for _, name := range []string{"scopes", "returns"} {
		src := "testdata/cleanup/" + name + ".c"
		sameAsGcc(t, src)
		func() {
			defer func(check bool) { frameCheck = check }(frameCheck)
			frameCheck = true
			sameAsGcc(t, src)
		}()
	}
}

// TestCleanupInstrumented: with -finstrument-functions the cleanups of a
// function run before its exit hook, as in gcc's code.
func TestCleanupInstrumented(t *testing.T) {
	requireInterop(t)
	const src = "testdata/cleanup/hooked.c"
	saved := instrument
	defer func() { instrument = saved }()
	instrument.on, instrument.skipFuncs, instrument.skipFiles = true, nil, nil
	want := gccOutput(t, src, "-finstrument-functions")
	dir := t.TempDir()
	obj, bin := filepath.Join(dir, "p.o"), filepath.Join(dir, "p")
	if err := compileObjPath(src, obj, []string{"third-party/picolibc/output/include"}); err != nil {
		t.Fatal(err)
	}
	if err := link(bin, []string{obj, buildLibgastonc(t)}); err != nil {
		t.Fatal(err)
	}
	if got := runOutput(t, bin); got != want {
		t.Error(firstDifference(got, want))
	}
}

// TestCleanupDiagnostics: what gcc says of a cleanup attribute that it does
// not take, or takes and ignores. With GASTON_CHECK_GCC set, gcc must say an
// error where the test expects one and a warning where it expects that. The
// call "f(&x)" is checked as every call is, which the tests of calls cover.
func TestCleanupDiagnostics(t *testing.T) {
	bin := driverBin(t)
	const anyError = "\x00" // the call f(&x) is wrong, each compiler in its words
	for i, tt := range []struct{ src, says string }{
		{"void f(int *p); int g __attribute__((cleanup(f)));", "warning: 'cleanup' attribute ignored"},
		{"void f(int *p); void h(void) { static int s __attribute__((cleanup(f))); }", "warning: 'cleanup' attribute ignored"},
		{"void f(int *p); void h(int a __attribute__((cleanup(f)))) { }", "warning: 'cleanup' attribute ignored"},
		{"void f(int *p); struct s { int m __attribute__((cleanup(f))); };", "warning: 'cleanup' attribute ignored"},
		{"void f(int *p); typedef int T __attribute__((cleanup(f)));", "warning: 'cleanup' attribute ignored"},
		{"void f(int *p); void h(void) { extern int e __attribute__((cleanup(f))); }", ""},
		{"void h(void) { int x __attribute__((cleanup(nosuch))); }", "cleanup argument not a function"},
		{"int v; void h(void) { int x __attribute__((cleanup(v))); }", "cleanup argument not a function"},
		{"void f(int *p); void h(void) { void (*fp)(int *) = f; int x __attribute__((cleanup(fp))); }", "cleanup argument not a function"},
		{"void f(int *p); void h(void) { int f; int x __attribute__((cleanup(f))); }", "cleanup argument not a function"},
		{"void h(void) { int x __attribute__((cleanup(later))); } void later(int *p) {}", "cleanup argument not a function"},
		{"void f(int *p); void h(void) { int x __attribute__((cleanup)); }", "wrong number of arguments specified for 'cleanup' attribute"},
		{"void f(int *p); void h(void) { int x __attribute__((cleanup(f, f))); }", "wrong number of arguments specified for 'cleanup' attribute"},
		{"void f(int *p); void h(void) { int x __attribute__((cleanup(\"f\"))); }", "cleanup argument not an identifier"},
		{"void f(int *p); void h(void) { int x __attribute__((cleanup(f$))); }", "cleanup argument not a function"},
		{"void f(void); void h(void) { int x __attribute__((cleanup(f))); }", anyError},
		{"void f(int *p, int q); void h(void) { int x __attribute__((cleanup(f))); }", anyError},
		{"void f(int *p); void h(void) { register int r __attribute__((cleanup(f))); }", "address of register variable 'r' requested"},
		// Taken without a word.
		{"int f(int *p); void h(void) { int x __attribute__((cleanup(f))); }", ""},
		{"void f$(int *p); void $f(int *p); void h(void) { int x __attribute__((cleanup(f$))); int y __attribute__((cleanup($f))); }", ""},
		{"void f\\u00e9(int *p); void fé$(int *p); void h(void) { int x __attribute__((cleanup(fé))); int y __attribute__((cleanup(f\\u00e9$))); }", ""},
		{"void f(void *p); void h(void) { int x __attribute__((cleanup(f))); goto l; { int y __attribute__((cleanup(f))); l: ; } }", ""},
		{"void f(int (*p)[3]); void h(void) { int a[3] __attribute__((cleanup(f))); }", ""},
		{"void f(int *p); void h(void) { __attribute__((cleanup(f))) int x, y; int z __attribute__((__cleanup__(f))); }", ""},
		{"void f(int *p); void h(void) { for (int i __attribute__((cleanup(f))) = 0, j; i < 2; i++, j++) { } int a __attribute__((aligned(16))), b; }", ""},
	} {
		dir := tree(t, map[string]string{"a.c": tt.src + "\n"})
		for _, cc := range []string{bin, "gcc"} {
			if cc == "gcc" && !checkGcc() {
				continue
			}
			got := runIn(t, dir, cc, "-std=gnu17", "-c", "-o", os.DevNull, "a.c")
			stderr := strings.NewReplacer("‘", "'", "’", "'").Replace(got.stderr)
			wantError := tt.says != "" && !strings.HasPrefix(tt.says, "warning: ")
			says := strings.TrimPrefix(tt.says, "warning: ")
			if tt.says == anyError {
				says = ""
			}
			if (got.status != 0) != wantError || !strings.Contains(stderr, says) || tt.says == "" && stderr != "" ||
				strings.HasPrefix(tt.says, "warning: ") && !strings.Contains(stderr, "warning: ") {
				t.Errorf("%d %s: %s: status %d, wanted %q in:\n%s", i, filepath.Base(cc), tt.src, got.status, tt.says, stderr)
			}
		}
	}
}
