package main

import (
	"debug/elf"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestFuncAlign: the aligned attribute on functions gives __alignof__ and the
// address of the code what gcc gives them, in gaston's programs and in an
// object of gaston's that GNU ld links, whose sections ask for the largest
// alignment of their functions.
func TestFuncAlign(t *testing.T) {
	const src = "testdata/funcalign/aligned.c"
	sameAsGcc(t, src)

	dir := t.TempDir()
	obj, bin := filepath.Join(dir, "a.o"), filepath.Join(dir, "a")
	if err := compileObjPath(src, obj, nil); err != nil {
		t.Fatal(err)
	}
	f, err := elf.Open(obj)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for name, want := range map[string]uint64{".text": 4096, ".text.own": 512} {
		if sec := f.Section(name); sec == nil || sec.Addralign != want {
			t.Errorf("section %s: %+v, want alignment %d", name, sec, want)
		}
	}
	if out, err := exec.Command("gcc", "-o", bin, obj).CombinedOutput(); err != nil {
		t.Fatalf("gcc: %v\n%s", err, out)
	}
	if got, want := runOutput(t, bin), gccOutput(t, src); got != want {
		t.Errorf("linked by gcc:\n%s", firstDifference(got, want))
	}
}

// TestFuncAlignof: what _Alignof says of a function depends on the place, and
// is known where a constant is needed, such as the bound of an array.
func TestFuncAlignof(t *testing.T) {
	sameAsGcc(t, "testdata/funcalign/alignof.c")
}
