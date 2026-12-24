package main

import (
	"os"
	"strings"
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

// TestEnum128: where gcc gives the enumeration a type of 128 bits, gaston has
// an error.
func TestEnum128(t *testing.T) {
	bin := driverBin(t)
	const type128 = "the values of the enumeration need a 128-bit type, which gaston does not support for enumerations"
	for _, tt := range []struct{ src, want string }{
		{"enum { A = 0xffffffffffffffff, B = -1 };", type128},
		{"enum { B = -1, A = 0x8000000000000000 };", type128},
		{"enum { A = 0x7fffffffffffffff, B, C = -1 };", type128},
		{"enum { A = 0xffffffffffffffff, B };", "the value of the enumeration constant 'B' does not fit in 64 bits"},
		{"enum { A = (__int128)1 << 64 };", "its value does not fit in 64 bits"},
		{"enum { A = 0xffffffffffffffff } __attribute__((mode(SI)));", "specified mode too small for enumerated values"},
	} {
		dir := tree(t, map[string]string{"a.c": tt.src + "\n"})
		r := runIn(t, dir, bin, "-c", "a.c")
		if r.status == 0 || !strings.Contains(r.stderr, tt.want) || strings.Count(r.stderr, "a.c:") != 1 {
			t.Errorf("%s\n\texit %d, %q, want %q", tt.src, r.status, r.stderr, tt.want)
		}
	}
}
