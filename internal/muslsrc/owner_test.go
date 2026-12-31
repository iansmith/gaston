package muslsrc

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSysrootOwner: a sysroot says for which machine it is, but one for AArch64,
// whose marker stays what it was.
func TestSysrootOwner(t *testing.T) {
	overlay, tree := t.TempDir(), t.TempDir()
	archive := filepath.Join(tree, "libc.a")
	for name, text := range map[string]string{archive: "", filepath.Join(CompilerIncludeDir(overlay), "own.h"): ""} {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(tree, "include"), 0o755); err != nil {
		t.Fatal(err)
	}
	other, third := &Port{Arch: "x86_64"}, &Port{Arch: "riscv64"}
	if a, b := AArch64.SysrootName(), other.SysrootName(); a != "musl-sysroot" || b != "musl-sysroot-x86_64" {
		t.Errorf("the names are %s and %s", a, b)
	}
	const plain = "musl installed by gaston's cmd/muslbuild\n"
	for _, c := range []struct {
		port   *Port
		marker string
		arch   string
	}{{AArch64, plain, ""}, {other, plain + "machine: x86_64\n", "x86_64"}} {
		dir := filepath.Join(t.TempDir(), "sys")
		if err := c.port.Install(dir, tree, overlay, Built{Archive: archive}); err != nil {
			t.Fatal(err)
		}
		if text, _ := os.ReadFile(filepath.Join(dir, SysrootMarker)); string(text) != c.marker {
			t.Errorf("%s: the marker is %q", c.port.Arch, text)
		}
		for _, p := range []*Port{AArch64, other, third} {
			if own, arch := p.Owns(dir); own != (p == c.port) || arch != c.arch {
				t.Errorf("a sysroot for %s: that of %s: %v, it names %q", c.port.Arch, p.Arch, own, arch)
			}
		}
	}
	if own, _ := AArch64.Owns(t.TempDir()); !own {
		t.Error("one without a marker is not for AArch64")
	}
	if own, _ := other.Owns(t.TempDir()); own {
		t.Error("one without a marker is for x86-64")
	}
}
