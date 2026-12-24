package main

import (
	"debug/elf"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestExternInit: "extern int x = 1;" at file scope defines x, with the
// linkage an earlier declaration gave it, and is warned about as gcc does; in
// a function it is an error.
func TestExternInit(t *testing.T) {
	const src = "testdata/externinit/defines.c"
	sameAsGcc(t, src, "-w")

	obj := filepath.Join(t.TempDir(), "defines.o")
	if err := compileObjPath(src, obj, []string{"third-party/picolibc/output/include"}); err != nil {
		t.Fatal(err)
	}
	f, err := elf.Open(obj)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	syms, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]elf.SymBind{
		"plain": elf.STB_GLOBAL, "arr": elf.STB_GLOBAL, "names": elf.STB_GLOBAL, "origin": elf.STB_GLOBAL,
		"declared": elf.STB_GLOBAL, "later": elf.STB_GLOBAL, "internal": elf.STB_LOCAL,
	}
	for _, s := range syms {
		bind, ok := want[s.Name]
		if !ok {
			continue
		}
		delete(want, s.Name)
		if s.Section == elf.SHN_UNDEF || elf.ST_BIND(s.Info) != bind {
			t.Errorf("%s: section %v, binding %v, want it defined and %v", s.Name, s.Section, elf.ST_BIND(s.Info), bind)
		}
	}
	for name := range want {
		t.Errorf("%s: no symbol", name)
	}

	bin := driverBin(t)
	for _, tt := range []struct {
		src, opts, says string
		fails           bool
	}{
		{"extern int x = 1;", "", "warning: 'x' initialized and declared 'extern'", false},
		{"extern int x = 1;", "-w", "", false},
		{"extern int x = 1;", "-Werror", "error: 'x' initialized and declared 'extern'", true},
		{"extern int x = 1;", "-Wall -Wextra", "warning: 'x' initialized and declared 'extern'", false},
		{"static int x; extern int x = 1;", "", "warning: 'x' initialized and declared 'extern'", false},
		{"extern int x = 1; int x = 2;", "", "'x'", true}, // defined twice, each compiler in its words
		{"extern int x = 1; static int x;", "", "static declaration of 'x' follows non-static declaration", true},
		{"void f(void) { extern int x = 1; }", "", "'x' has both 'extern' and ", true},
		{"extern int x; int x = 1;", "", "", false},
	} {
		dir := tree(t, map[string]string{"a.c": tt.src + "\n"})
		for _, cc := range []string{bin, "gcc"} {
			if cc == "gcc" && !checkGcc() {
				continue
			}
			got := runIn(t, dir, cc, append(strings.Fields(tt.opts), "-c", "-o", os.DevNull, "a.c")...)
			stderr := strings.NewReplacer("‘", "'", "’", "'").Replace(got.stderr)
			if (got.status != 0) != tt.fails || !strings.Contains(stderr, tt.says) || tt.says == "" && stderr != "" {
				t.Errorf("%s: %s %s: status %d, wanted %q in:\n%s", filepath.Base(cc), tt.opts, tt.src, got.status, tt.says, stderr)
			}
		}
	}
}
