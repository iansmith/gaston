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

// TestUnreachedStatements: what no path reaches is not compiled, as under gcc
// -O0: the cases that a switch of known value does not select, and what
// follows a jump or a loop without an end. The file calls a function that
// does not exist in every such place, and gcc links it too.
func TestUnreachedStatements(t *testing.T) {
	checkGccProgram(t, "testdata/unreached.want", "testdata/unreached.c")
}

// TestUnreachedEntry: a statement whose start nothing reaches and that a label
// leads into (the arm of "if (0)", the body of "while (0)", a block after a
// return) is compiled from the label on, and so is what it contains, as under
// gcc -O0. The file calls a function that does not exist in every place that
// precedes such a label, and gcc links it too.
func TestUnreachedEntry(t *testing.T) {
	checkGccProgram(t, "testdata/unreached_entry.want", "testdata/unreached_entry.c")
}

// TestUnreachedLoopParts: the third expression of a for statement and the
// condition of a do statement are compiled only if the body ends or continues,
// a switch statement whose every label leads to a return does not end, and the
// condition of a loop that nothing reaches is not compiled although its
// operands would have to be evaluated. The file calls a function that does not
// exist in each such place, and gcc links it too.
func TestUnreachedLoopParts(t *testing.T) {
	checkGccProgram(t, "testdata/unreached_loop.want", "testdata/unreached_loop.c")
}
