package main

import (
	"debug/elf"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// <alloca.h> alone, from every set of headers of the default runtime, compiles
// without a word and makes alloca(n) the builtin, as gcc's does: no function
// of that name is called, in a strict standard either.
func TestAllocaHeader(t *testing.T) {
	const src = `#include <alloca.h>
int printf(const char *, ...);
static int sum(int n) {
    char *p = alloca(n);
    int s = 0;
    for (int i = 0; i < n; i++) p[i] = i;
    for (int i = 0; i < n; i++) s += p[i];
    return s;
}
int main(void) {
    for (int i = 0; i < 3; i++) printf("%d\n", sum(100));
    return 0;
}
`
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	tree_ := os.Getenv(picolibcTreeEnv)
	if tree_ == "" {
		tree_ = filepath.Join(root, picolibcTree)
	}
	installed := filepath.Join(root, "third-party", "picolibc", "output", "include")
	nostdinc := func(dirs ...string) []string {
		args := []string{"-nostdinc"}
		for _, d := range append(dirs, filepath.Join(root, "libc")) {
			args = append(args, "-I", d)
		}
		return args
	}
	bin := driverBin(t)
	for _, set := range []struct {
		name, cdefs string // cdefs: where the set says it has the builtin
		args        []string
	}{
		{"built-in", "", []string{"--sysroot=" + root}},
		{"the archive's tree", tree_ + "/libm/include/sys/cdefs.h", nostdinc(tree_+"/libm/include", tree_+"/picolibc/libc/include")},
		{"installed", installed + "/sys/cdefs.h", nostdinc(installed)},
	} {
		t.Run(set.name, func(t *testing.T) {
			if set.cdefs != "" {
				text, err := os.ReadFile(set.cdefs)
				if err != nil {
					t.Skip("no headers: build-native.sh makes them")
				}
				// Installed headers follow the patch when the archive is
				// next installed.
				if !strings.Contains(string(text), "defined(__GASTON__)") {
					t.Skipf("%s is from before the patch that sets __HAVE_BUILTIN_ALLOCA for gaston", set.cdefs)
				}
			}
			for _, std := range []string{"-std=gnu17", "-std=c11"} {
				dir := tree(t, map[string]string{"a.c": src})
				got := runIn(t, dir, bin, append(set.args, std, "-c", "a.c", "-o", "a.o")...)
				if got.status != 0 || got.stderr != "" {
					t.Errorf("%s: status %d: %s", std, got.status, got.stderr)
					continue
				}
				f, err := elf.Open(filepath.Join(dir, "a.o"))
				if err != nil {
					t.Fatal(err)
				}
				symbols, err := f.Symbols()
				f.Close()
				if err != nil {
					t.Fatal(err)
				}
				for _, s := range symbols {
					if s.Name == "alloca" {
						t.Errorf("%s: alloca is a function in the object, not the builtin", std)
					}
				}
				t.Run("run "+std, func(t *testing.T) {
					requireInterop(t)
					if got := runIn(t, dir, "gcc", "-static", std, "-o", "ref", "a.c"); got.status != 0 {
						t.Fatal(got.stderr)
					}
					// gcc's linker and C library give printf; the object is
					// gaston's.
					if got := runIn(t, dir, "gcc", "-static", "-o", "a", "a.o"); got.status != 0 {
						t.Fatal(got.stderr)
					}
					if a, b := runIn(t, dir, filepath.Join(dir, "a")), runIn(t, dir, filepath.Join(dir, "ref")); a != b {
						t.Errorf("gaston's: %+v, gcc's: %+v", a, b)
					}
				})
			}
		})
	}
}
