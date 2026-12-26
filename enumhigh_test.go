package main

import (
	"os"
	"testing"
)

// TestEnumHigh: enumeration constants above LONG_MAX, and the types of
// enumerations and constants in general, with gcc's output beside the program.
func TestEnumHigh(t *testing.T) {
	requireInterop(t)
	want, err := os.ReadFile("testdata/enum_high.want")
	if err != nil {
		t.Fatal(err)
	}
	for _, std := range []string{"-std=gnu17", "-std=c17", "-std=c2x"} {
		if got := gccOutput(t, "testdata/enum_high.c", std); got != string(want) {
			t.Errorf("gcc %s:\n%s\nwant\n%s", std, got, want)
		}
	}
	dir := t.TempDir()
	if err := compileObjPath("testdata/enum_high.c", dir+"/p.o", nil); err != nil {
		t.Fatal(err)
	}
	if err := link(dir+"/p", []string{dir + "/p.o", buildLibgastonc(t)}); err != nil {
		t.Fatal(err)
	}
	if got := runOutput(t, dir+"/p"); got != string(want) {
		t.Errorf("gaston:\n%s\nwant\n%s", got, want)
	}
}
