package muslsrc

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestSecondPort builds a selection and a sysroot for a machine that is not
// AArch64, from a tree that has files for both.
func TestSecondPort(t *testing.T) {
	port := &Port{Arch: "x86_64", exports: []string{"setjmp"}, asm: map[string]asmException{
		"src/setjmp/x86_64/setjmp.s": {LinkerEmitted, false, reasonPrimitive},
		"src/string/x86_64/memcpy.s": {Build, false, reasonMemops},
		"src/ldso/x86_64/dlsym.s":    {LinkerEmitted, true, reasonDynamic},
	}}
	root := tree(t, map[string]string{
		"src/setjmp/setjmp.c":         "",
		"src/setjmp/x86_64/setjmp.s":  "",
		"src/setjmp/aarch64/setjmp.s": "",
		"src/string/memcpy.c":         "",
		"src/string/x86_64/memcpy.s":  "",
		"src/string/memset.c":         "",
		"src/string/aarch64/memset.S": "",
		"src/ldso/dlsym.c":            "",
		"src/ldso/x86_64/dlsym.s":     "",
		"arch/x86_64/bits/own.h":      "second",
		"arch/aarch64/bits/own.h":     "first",
		"arch/aarch64/bits/other.h":   "first",
	})
	sel, err := port.Select(root)
	if err != nil {
		t.Fatal(err)
	}
	got := byPath(sel)
	for p, want := range map[string]File{
		"src/setjmp/setjmp.c":         {Class: ReplacedBy, By: "src/setjmp/x86_64/setjmp.s"},
		"src/setjmp/x86_64/setjmp.s":  {Class: LinkerEmitted},
		"src/setjmp/aarch64/setjmp.s": {Class: OutOfScopeArch},
		"src/string/memcpy.c":         {Class: ReplacedBy, By: "src/string/x86_64/memcpy.s"},
		"src/string/x86_64/memcpy.s":  {Class: Build},
		"src/string/memset.c":         {Class: Build},
		"src/string/aarch64/memset.S": {Class: OutOfScopeArch},
		"src/ldso/dlsym.c":            {Class: Build},
		"src/ldso/x86_64/dlsym.s":     {Class: LinkerEmitted},
	} {
		if f := got[p]; f.Class != want.Class || f.By != want.By {
			t.Errorf("%s: %s by %q, want %s by %q", p, f.Class, f.By, want.Class, want.By)
		}
		if f := got[p]; strings.Contains(f.Reason, "aarch64") {
			t.Errorf("%s: %s", p, f.Reason)
		}
	}

	for _, dirs := range [][]string{port.IncludeDirs("m", "o"), port.UserIncludeDirs("m", "o"), port.UserFlags("m", "o")} {
		if all := strings.Join(dirs, " "); strings.Contains(all, "aarch64") || !strings.Contains(all, "o/arch/x86_64") || !strings.Contains(all, "m/arch/x86_64") {
			t.Errorf("directories %s", all)
		}
	}
	if flags := port.SharedLinkFlags("m"); !slices.Contains(flags, "-Wl,-u,setjmp") || slices.Contains(flags, "-Wl,-u,ceil") {
		t.Errorf("options for the shared library: %v", flags)
	}
	if loader := port.DefaultLoader(); loader != "/lib/ld-musl-x86_64.so.1" {
		t.Errorf("the loader is %s", loader)
	}

	lib := t.TempDir()
	built := Built{Archive: filepath.Join(lib, "libc.a"), Shared: filepath.Join(lib, "libc.so"), SysLibDir: "/opt"}
	overlay := t.TempDir()
	header := filepath.Join(CompilerIncludeDir(overlay), "own.h")
	if err := os.Mkdir(filepath.Dir(header), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{built.Archive, built.Shared, header} {
		if err := os.WriteFile(f, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sys := filepath.Join(t.TempDir(), "sys")
	if err := port.Install(sys, root, overlay, built); err != nil {
		t.Fatal(err)
	}
	if text, _ := os.ReadFile(filepath.Join(sys, "include/bits/own.h")); string(text) != "second" {
		t.Errorf("own.h has %q", text)
	}
	if _, err := os.Stat(filepath.Join(sys, "include/bits/other.h")); err == nil {
		t.Error("the sysroot has a header of the other machine")
	}
	if to, _ := os.Readlink(filepath.Join(sys, "lib/ld-musl-x86_64.so.1")); to != "libc.so" {
		t.Errorf("the loader is a link to %q", to)
	}
	if text, _ := os.ReadFile(filepath.Join(sys, "lib", SysrootLoader)); string(text) != "/opt/ld-musl-x86_64.so.1\n" {
		t.Errorf("%s has %q", SysrootLoader, text)
	}
}

// The functions of the package are those of the port for AArch64.
func TestDefaultPort(t *testing.T) {
	if AArch64.LoaderName() != LoaderName || AArch64.DefaultLoader() != DefaultLoader || DefaultLoader != "/lib/ld-musl-aarch64.so.1" {
		t.Errorf("loader %s and %s", DefaultLoader, AArch64.DefaultLoader())
	}
	if !slices.Equal(SharedLinkFlags("m"), AArch64.SharedLinkFlags("m")) || len(AArch64.exports) != 46 {
		t.Errorf("%d functions of the linker in libc.so", len(AArch64.exports))
	}
}
