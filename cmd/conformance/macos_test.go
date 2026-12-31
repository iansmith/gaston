package main

import (
	"slices"
	"testing"
)

func TestMacOSLinker(t *testing.T) {
	for _, ld := range []string{"apple", "gaston"} {
		cfg := config{linker: "gaston"}
		cfg.useMacOS(ld)
		if cfg.ref != "/usr/bin/cc" || !slices.Contains(cfg.refFlags, "-mmacosx-version-min=13.0") {
			t.Errorf("%s: reference %s %v", ld, cfg.ref, cfg.refFlags)
		}
		linker, flags := "gaston", []string{macTarget}
		if ld == "apple" {
			linker, flags = cfg.ref, []string{"-mmacosx-version-min=13.0"}
		}
		if cfg.linker != linker || !slices.Equal(cfg.linkMode, flags) {
			t.Errorf("%s: got %s %v", ld, cfg.linker, cfg.linkMode)
		}
	}
}
