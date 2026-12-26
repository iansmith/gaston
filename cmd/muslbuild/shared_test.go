package main

import (
	"debug/elf"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestBuildShared: the shared library has the C files compiled once more as
// position independent code, the loader, and the routines of the linker in the
// place of the assembly; its names are those of dynamic.list and the
// interface. A file that fails leaves it out.
func TestBuildShared(t *testing.T) {
	dir := t.TempDir()
	gaston := filepath.Join(dir, "gaston")
	if out, err := exec.Command("go", "build", "-o", gaston, "gaston").CombinedOutput(); err != nil {
		t.Skipf("cannot build gaston: %v\n%s", err, out)
	}
	write := func(name, body string) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("musl/arch/aarch64/a.h", "")
	write("musl/crt/crt1.c", "int start;\n")
	write("musl/dynamic.list", "{ environ; };\n")
	write("musl/src/env/environ.c", "char **environ;\n#ifdef __PIC__\nint of_pic;\n#endif\n")
	// What the routines of the linker call.
	write("musl/src/signal/sigsetjmp_tail.c", "int __sigsetjmp_tail(void *jb, int ret) { return ret; }\nlong __syscall_ret(unsigned long r) { return r; }\n")
	write("musl/src/ldso/dlsym.c", "int dlsym_generic;\n")
	write("musl/src/ldso/aarch64/dlsym.s", "must not be assembled\n")
	write("musl/ldso/dlstart.c", "void _dlstart_c(unsigned long *sp, unsigned long *dynv) { for (;;); }\n")
	write("musl/ldso/dynlink.c", "__attribute__((visibility(\"hidden\"))) void *__dlsym(void *h, const char *s, void *ra) { return ra; }\n")
	write("overlay/generated/version.h", "")
	build := func() *summary {
		t.Helper()
		sum, err := buildAndPublish(config{gaston: gaston, musl: filepath.Join(dir, "musl"),
			overlay: filepath.Join(dir, "overlay"), out: filepath.Join(dir, "out"), jobs: 4, timeout: time.Minute})
		if err != nil {
			t.Fatal(err)
		}
		return sum
	}

	sum := build()
	if sum.ok != 8 || sum.failed != 0 {
		t.Errorf("ok=%d failed=%d, want 8 and 0", sum.ok, sum.failed)
	}
	f, err := elf.Open(sum.shared)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	syms, err := f.DynamicSymbols()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range syms {
		if s.Section != elf.SHN_UNDEF {
			names = append(names, s.Name)
		}
		if s.Name == "_dlstart" && s.Value != f.Entry {
			t.Errorf("the entry point is %#x, _dlstart %#x", f.Entry, s.Value)
		}
	}
	for name, want := range map[string]bool{"environ": true, "of_pic": true, "dlsym": true, "setjmp": true, "sqrt": true,
		"_dlstart": true, "__dlsym": false, "dlsym_generic": false, "start": false, "__crtjmp": false} {
		if slices.Contains(names, name) != want {
			t.Errorf("%s exported: %v, want %v", name, !want, want)
		}
	}
	if soname, _ := f.DynString(elf.DT_SONAME); len(soname) != 0 {
		t.Errorf("DT_SONAME %q: musl's has none", soname)
	}

	write("musl/ldso/dynlink.c", "#error no\n")
	sum = build()
	report, err := os.ReadFile(sum.report)
	if err != nil {
		t.Fatal(err)
	}
	if sum.shared != "" || sum.failed != 1 || !strings.Contains(string(report), "failed\tldso/dynlink.c (shared)\t") {
		t.Errorf("shared library %q, %d failed, report:\n%s", sum.shared, sum.failed, report)
	}
	if _, err := os.Stat(filepath.Join(dir, "out", "libmusl.so")); err == nil {
		t.Error("the library of the run before is still there")
	}
}
