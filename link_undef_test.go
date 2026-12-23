package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func compileLinkUndef(t *testing.T, name string) string {
	t.Helper()
	obj := filepath.Join(t.TempDir(), name+".o")
	if errs := compileUnit(muslUnit{src: "testdata/link_undef/" + name + ".c"}, sweepOptions{}, obj); errs != "" {
		t.Fatal(errs)
	}
	return obj
}

// TestLinkUndefined: a strong reference to a symbol that nothing defines fails
// the link, also outside musl mode, and the error names both the symbol and the
// object that refers to it.
func TestLinkUndefined(t *testing.T) {
	for name, syms := range map[string][]string{
		"call":   {"not_defined_anywhere"},
		"object": {"used_in_code", "used_in_data"},
	} {
		obj := compileLinkUndef(t, name)
		err := link(filepath.Join(t.TempDir(), "prog"), []string{obj})
		for _, sym := range syms {
			if want := "'" + sym + "' (referenced by " + obj + ")"; err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: got error %v, want %s", name, err, want)
			}
		}
	}
}

// TestLinkUndefinedWeak: an undefined weak symbol does not need a definition.
func TestLinkUndefinedWeak(t *testing.T) {
	requireProgRunner(t)
	bin := filepath.Join(t.TempDir(), "prog")
	if err := link(bin, []string{compileLinkUndef(t, "weak")}); err != nil {
		t.Fatal(err)
	}
	if out, err := progCmd(bin).CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
}
