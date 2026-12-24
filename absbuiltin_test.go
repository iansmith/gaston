package main

import (
	"maps"
	"path/filepath"
	"strings"
	"testing"
)

// TestAbsBuiltin: the absolute value functions are operations (values.c), and
// which calls of a program's own functions with their names are operations
// too is what gcc makes of the same options.
func TestAbsBuiltin(t *testing.T) {
	sameAsGcc(t, "testdata/absbuiltin/values.c", "-lm")

	libPath := buildLibgastonc(t)
	defer func(std cStandard, off bool, names map[string]bool) {
		cStd, noBuiltin, noBuiltinNames = std, off, names
	}(cStd, noBuiltin, maps.Clone(noBuiltinNames))
	// The first line of own.c's output under each set of options: the rest of
	// the lines follow abs and fabs. gccOutput checks all of them.
	for _, tt := range []struct{ options, byName string }{
		{"", "1 2 3 4 5 6 7"},
		{"-std=gnu89", "1 2 3 4 5 6 7"},
		{"-std=c99", "1 2 3 4 5 6 7"},
		{"-std=c89", "100 2 3 4 500 600 700"}, // the C99 names are ordinary functions
		{"-fno-builtin", "100 200 300 400 500 600 700"},
		{"-ffreestanding", "100 200 300 400 500 600 700"},
		{"-ffreestanding -fhosted", "1 2 3 4 5 6 7"},
		{"-fno-builtin -fbuiltin", "1 2 3 4 5 6 7"},
		{"-fno-builtin-abs -fno-builtin-fabs", "1 2 300 400 5 6 7"},
		{"-fno-builtin-llabs -fno-builtin-imaxabs -fno-builtin-fabsl", "100 2 3 4 5 600 700"},
	} {
		for _, name := range []string{"own", "own_static"} {
			src := "testdata/absbuiltin/" + name + ".c"
			options := strings.Fields(tt.options)
			want := gccOutput(t, src, options...)
			cStd, noBuiltin, noBuiltinNames = gnu17, false, map[string]bool{}
			for _, o := range options {
				if std, ok := strings.CutPrefix(o, "-std="); ok {
					var err error
					if cStd, err = parseCStandard(std); err != nil {
						t.Fatal(err)
					}
				} else if !builtinOption(o[1:]) {
					t.Fatalf("%s is not an option about builtins", o)
				}
			}
			dir := t.TempDir()
			obj, bin := filepath.Join(dir, "p.o"), filepath.Join(dir, "p")
			if err := compileObjPath(src, obj, nil); err != nil {
				t.Fatal(err)
			}
			if err := link(bin, []string{obj, libPath}); err != nil {
				t.Fatal(err)
			}
			got := runOutput(t, bin)
			if got != want {
				t.Errorf("%s %s:\n%s", name, tt.options, firstDifference(got, want))
			}
			if name == "own" && !strings.HasPrefix(want, "by name: "+tt.byName+"\n") {
				t.Errorf("own %s: gcc's program prints %q, the test expects %q", tt.options, strings.SplitN(want, "\n", 2)[0], tt.byName)
			}
		}
	}
}

// TestAbsBuiltinNoLibrary: the __builtin_ spellings need no C library.
func TestAbsBuiltinNoLibrary(t *testing.T) {
	irp := irOf(t, `int f(int x, long y, double d) { return __builtin_abs(x) + (int)__builtin_labs(y) +
		(int)__builtin_llabs(y) + (int)__builtin_imaxabs(y) + (int)__builtin_fabs(d) + (int)__builtin_fabsf(d) + (int)__builtin_fabsl(d); }`)
	for _, q := range irFunc(t, irp, "f").Quads {
		if q.Op == IRCall {
			t.Errorf("a call of %s", q.Extra)
		}
	}
}

// TestAbsBuiltinOptions: the options reach the compiler from the command line.
func TestAbsBuiltinOptions(t *testing.T) {
	requireInterop(t)
	bin := driverBin(t)
	dir := tree(t, map[string]string{"a.c": "int abs(int x) { return 30; }\nint main(void) { int c = -3; return abs(c); }\n"})
	for _, tt := range []struct {
		options string
		status  int
	}{
		{"", 3},
		{"-fno-builtin", 30},
		{"-ffreestanding", 30},
		{"-fno-builtin-abs", 30},
		{"-fno-builtin-labs", 3},
		{"-fno-builtin -fbuiltin", 3},
		{"-ffreestanding -fhosted", 3},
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
