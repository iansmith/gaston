package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestInstrumentFunctions: with -finstrument-functions the program of
// testdata/instrument prints what gcc's prints: the hooks run around every
// function that is not excluded by the attribute or by one of the two lists,
// in gcc's order, with the function's address and a return address in its
// caller, and the exit hook after the returned value is computed.
func TestInstrumentFunctions(t *testing.T) {
	requireInterop(t)
	const src = "testdata/instrument/hooks.c"
	libPath := buildLibgastonc(t)
	saved := instrument
	defer func() { instrument = saved }()
	for _, tt := range []struct {
		options string
		lines   int // of the program's output
	}{
		{"", 13},
		{"-finstrument-functions", 53},
		{"-finstrument-functions -finstrument-functions-exclude-function-list=excluded,fact", 45},
		{"-finstrument-functions -finstrument-functions-exclude-file-list=nosuch,hooks", 13},
		{"-finstrument-functions -finstrument-functions-exclude-file-list=nosuch", 53},
		{"-finstrument-functions -fno-instrument-functions", 13},
	} {
		options := strings.Fields(tt.options)
		want := gccOutput(t, src, options...)
		if n := strings.Count(want, "\n"); n != tt.lines {
			t.Errorf("%s: gcc's program prints %d lines, the test expects %d", tt.options, n, tt.lines)
		}
		instrument.on, instrument.skipFuncs, instrument.skipFiles = false, nil, nil
		for _, o := range options {
			if !instrumentOption(o[1:]) {
				t.Fatalf("%s is not an option of instrumentation", o)
			}
		}
		dir := t.TempDir()
		obj, bin := filepath.Join(dir, "p.o"), filepath.Join(dir, "p")
		if err := compileObjPath(src, obj, []string{"third-party/picolibc/output/include"}); err != nil {
			t.Fatal(err)
		}
		if err := link(bin, []string{obj, libPath}); err != nil {
			t.Fatal(err)
		}
		if got := runOutput(t, bin); got != want {
			t.Errorf("%s:\n%s", tt.options, firstDifference(got, want))
		}
		if got := runOutput(t, linkMusl(t, compileForMusl(t, src))); got != want {
			t.Errorf("%s with musl:\n%s", tt.options, firstDifference(got, want))
		}
	}
}

// TestInstrumentOptions: the options reach the compiler from the command line.
func TestInstrumentOptions(t *testing.T) {
	requireInterop(t)
	bin := driverBin(t)
	dir := tree(t, map[string]string{"a.c": `#define QUIET __attribute__((no_instrument_function))
int n;
QUIET void __cyg_profile_func_enter(void *fn, void *site) { n += 1; }
QUIET void __cyg_profile_func_exit(void *fn, void *site) { n += 10; }
int f(void) { return 0; }
QUIET int main(void) { f(); f(); return n; }
`})
	for _, tt := range []struct {
		options string
		status  int
	}{
		{"", 0},
		{"-finstrument-functions", 22},
		{"-finstrument-functions -fno-instrument-functions", 0},
		{"-finstrument-functions -finstrument-functions-exclude-function-list=g,f", 0},
		{"-finstrument-functions -finstrument-functions-exclude-file-list=a.c", 0},
		{"-finstrument-functions -finstrument-functions-exclude-file-list=b.c", 22},
	} {
		for _, cc := range []string{bin, "gcc"} {
			if cc == "gcc" && !checkGcc() {
				continue
			}
			args := append(strings.Fields(tt.options), "-o", "a", "a.c")
			if got := runIn(t, dir, cc, args...); got.status != 0 {
				t.Fatalf("%s %s: %s", filepath.Base(cc), tt.options, got.stderr)
			}
			if got := runIn(t, dir, filepath.Join(dir, "a")).status; got != tt.status {
				t.Errorf("%s %s: the program exits with %d, want %d", filepath.Base(cc), tt.options, got, tt.status)
			}
		}
	}
}
