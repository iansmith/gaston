package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestBuild runs the driver with a real gaston over a small tree: good files
// reach the archive and crt objects, a bad one is reported, and stale outputs
// of an earlier run are gone.
func TestBuild(t *testing.T) {
	dir := t.TempDir()
	gaston := filepath.Join(dir, "gaston")
	if out, err := exec.Command("go", "build", "-o", gaston, "gaston").CombinedOutput(); err != nil {
		t.Skipf("cannot build gaston: %v\n%s", err, out)
	}

	files := map[string]string{
		"musl/arch/aarch64/a.h":         "",
		"musl/include/api.h":            "int good(void);\n",
		"musl/crt/crt1.c":               "#ifndef CRT\n#error CRT not defined\n#endif\nint start(void) { return 0; }\n",
		"musl/crt/rcrt1.c":              "#error no\n",
		"musl/src/a/good.c":             "#include <api.h>\nint good(void) { return _XOPEN_SOURCE; }\n",
		"musl/src/a/bad.c":              "#include <stdarg.h>\nint bad;\n",
		"musl/src/a/asm.c":              "int asm_user(void) { __asm__(\"nop\"); return 0; }\n",
		"musl/src/a/ld.c":               "#if __LDBL_MANT_DIG__ != 113\n#error long double is not binary128\n#endif\nint ld;\n",
		"musl/src/ldso/dlsym.c":         "int dlsym_generic;\n",
		"musl/src/ldso/aarch64/dlsym.s": "must not be assembled\n",
		"overlay/generated/version.h":   "",
		"out/rcrt1.o":                   "stale",
		"out/musl-obj/stale.o":          "stale",
	}
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(dir, "out")

	sum, err := buildAndPublish(config{
		gaston:  gaston,
		musl:    filepath.Join(dir, "musl"),
		overlay: filepath.Join(dir, "overlay"),
		out:     out,
		jobs:    4,
		timeout: time.Minute,

		noShared: true, // TestBuildShared
	})
	if err != nil {
		t.Fatal(err)
	}
	if sum.ok != 4 || sum.failed != 3 {
		t.Errorf("ok=%d failed=%d, want 4 and 3", sum.ok, sum.failed)
	}

	report, err := os.ReadFile(sum.report)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"ok\tsrc/a/good.c\t",
		"ok\tcrt/crt1.c\t",
		"ok\tsrc/a/ld.c\t",      // -musl: long double is binary128
		"failed\tsrc/a/bad.c\t", // -nostdinc: musl/ has no stdarg.h here
		"failed\tcrt/rcrt1.c\t",
		"failed\tsrc/a/asm.c\t", // never compiled without its asm
		"ok\tsrc/ldso/dlsym.c\t",
		"skipped\tsrc/ldso/aarch64/dlsym.s\tlinker-emitted: ",
	} {
		if !strings.Contains(string(report), want) {
			t.Errorf("report lacks %q:\n%s", want, report)
		}
	}
	if !strings.Contains(string(report), "stdarg.h") {
		t.Errorf("report lacks the first error line:\n%s", report)
	}

	for name, exists := range map[string]bool{
		"libmusl.a": true, "crt1.o": true, "rcrt1.o": false,
		"musl-obj/src/a/good.o": true, "musl-obj/stale.o": false,
	} {
		_, err := os.Stat(filepath.Join(out, filepath.FromSlash(name)))
		if (err == nil) != exists {
			t.Errorf("%s: exists=%v, want %v", name, err == nil, exists)
		}
	}
	lib, err := os.ReadFile(sum.archive)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(lib), "good.o/") || strings.Contains(string(lib), "crt1.o/") {
		t.Errorf("archive must hold good.o and not crt1.o")
	}
}
