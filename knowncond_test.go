package main

import (
	"path/filepath"
	"testing"
)

// TestKnownConditions: a condition that is not constant but has one value,
// like "x && 0", excludes code as a constant one does, and its operands are
// still evaluated.
func TestKnownConditions(t *testing.T) {
	requireProgRunner(t)
	dir := t.TempDir()
	obj := filepath.Join(dir, "t.o")
	if errs := compileUnit(muslUnit{src: "testdata/known_conditions.c"}, sweepOptions{}, obj); errs != "" {
		t.Fatal(errs)
	}
	o, err := loadObjFile(obj)
	if err != nil {
		t.Fatal(err)
	}
	for _, sym := range o.syms {
		if isUndefRef(sym) {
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
