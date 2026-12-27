package main

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestBuiltinHeadersTwice includes each built-in header twice, as one library's
// <string.h> does with <stddef.h>.
func TestBuiltinHeadersTwice(t *testing.T) {
	bin := driverBin(t)
	for _, name := range slices.Sorted(maps.Keys(allBuiltinHeaders())) {
		inc := "#include <" + name + ">\n"
		// The gaston beside this test has no libc/, so these are the built-in
		// ones.
		dir := tree(t, map[string]string{"a.c": inc + inc + "int main(void) { return 0; }\n"})
		once := tree(t, map[string]string{"a.c": inc + "int main(void) { return 0; }\n"})
		if got := runIn(t, once, bin, "-c", "a.c"); got.status != 0 {
			continue // not this test's business
		}
		if got := runIn(t, dir, bin, "-c", "a.c"); got.status != 0 {
			t.Errorf("<%s> twice: %s", name, got.stderr)
		}
	}
	dir := tree(t, map[string]string{"a.c": "#include <stddef.h>\n#define __need_wint_t\n#include <stddef.h>\nwint_t w;\n" +
		"#include <assert.h>\n#define NDEBUG\n#include <assert.h>\nvoid f(void) { assert(0); }\n"})
	if got := runIn(t, dir, bin, "-c", "a.c"); got.status != 0 {
		t.Errorf("wint_t and assert.h again: %s", got.stderr)
	}
}

// TestDefaultRuntime checks that the default runtime is found from the
// executable, --sysroot or $GASTON_RUNTIME, so that gaston does the same in
// every directory.
func TestDefaultRuntime(t *testing.T) {
	requireProgRunner(t)
	copyFile := func(to, from string, mode os.FileMode) {
		t.Helper()
		data, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(to, data, mode); err != nil {
			t.Fatal(err)
		}
	}
	// The layout of the repository: build/gaston and libc/ above it.
	root := t.TempDir()
	headers, err := filepath.Glob("libc/*.h")
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range headers {
		copyFile(filepath.Join(root, h), h, 0o644)
	}
	copyFile(filepath.Join(root, "build", runtimeArchive), "third-party/picolibc/output/lib/"+runtimeArchive, 0o644)
	bin := filepath.Join(root, "build", "gaston")
	away := driverBin(t)
	copyFile(bin, away, 0o755)

	dir := tree(t, map[string]string{
		"hello.c": `#include <stdio.h>
#include <string.h>
#include <stddef.h>
#include <float.h>
#include <stddef.h>
int main(void) {
    char b[8];
    size_t *m = NULL;
    strcpy(b, "hi");
    printf("%s %d %d\n", b, LDBL_MANT_DIG, m == NULL);
    return 0;
}
`,
	})
	var printed []string
	check := func(cc string, args ...string) {
		t.Helper()
		if got := runIn(t, dir, cc, append(args, "hello.c", "-o", "p")...); got.status != 0 {
			t.Errorf("%v: %s", args, got.stderr)
			return
		}
		out, err := progCmd(filepath.Join(dir, "p")).Output()
		if err != nil || !strings.HasPrefix(string(out), "hi ") {
			t.Errorf("%v: printed %q, %v", args, out, err)
		}
		printed = append(printed, string(out))
	}
	check(bin)
	// --sysroot and $GASTON_RUNTIME name one directory for both.
	copyFile(filepath.Join(root, runtimeArchive), filepath.Join(root, "build", runtimeArchive), 0o644)
	check(away, "--sysroot="+root)
	t.Setenv(runtimeEnv, root)
	check(away)
	t.Setenv(runtimeEnv, "")
	if len(slices.Compact(printed)) > 1 {
		t.Errorf("the programs differ: %q", printed)
	}
	// From the root of the repository too: the working directory does not count.
	got := runIn(t, ".", away, "-M", filepath.Join(dir, "hello.c"))
	if strings.Contains(got.stdout, "libc/") {
		t.Errorf("-M found libc/ in the working directory: %s", got.stdout)
	}
	if got := runIn(t, dir, away, "hello.c"); got.status == 0 || !strings.Contains(got.stderr, "no "+runtimeArchive+" found in ") {
		t.Errorf("without a runtime: status %d: %s", got.status, got.stderr)
	}
}
