package main

import (
	"path/filepath"
	"testing"
)

// TestUnreachableCalls: code that a constant condition excludes leaves no
// reference to the functions it calls, and what a label or an address keeps
// alive still runs.
func TestUnreachableCalls(t *testing.T) {
	requireProgRunner(t)
	dir := t.TempDir()
	obj := filepath.Join(dir, "t.o")
	if errs := compileUnit(muslUnit{src: "testdata/unreachable_calls.c"}, sweepOptions{}, obj); errs != "" {
		t.Fatal(errs)
	}
	o, err := loadObjFile(obj)
	if err != nil {
		t.Fatal(err)
	}
	for _, sym := range o.syms {
		if isUndefRef(sym) && sym.name != "absent" {
			t.Errorf("reference to %s", sym.name)
		}
	}
	bin := filepath.Join(dir, "prog")
	if err := link(bin, []string{obj}); err != nil {
		t.Fatal(err)
	}
	if out, err := progCmd(bin).CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
}
