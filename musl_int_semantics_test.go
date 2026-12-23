package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// intSemanticsTests cover C value semantics: integer arithmetic, conversions
// and calls. Each names testdata/<name>.c; the output must equal
// testdata/<name>.out, which is what gcc 13 produces for the same source on
// AArch64 Linux (gcc -w -O0).
var intSemanticsTests = []string{
	"funcptr_signature",
	"typeof_types",
}

func TestIntSemantics(t *testing.T) {
	requireProgRunner(t)
	libPath := buildLibgastonc(t)
	for _, name := range intSemanticsTests {
		t.Run(name, func(t *testing.T) {
			want, err := os.ReadFile("testdata/" + name + ".out")
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			obj, bin := filepath.Join(dir, name+".o"), filepath.Join(dir, name)
			if err := compileObjPath("testdata/"+name+".c", obj, nil); err != nil {
				t.Fatalf("compile: %v", err)
			}
			if err := link(bin, []string{obj, libPath}); err != nil {
				t.Fatalf("link: %v", err)
			}
			out, err := progCmd(bin).Output()
			if err != nil {
				t.Errorf("run: %v", err)
			}
			got := strings.Split(string(out), "\n")
			exp := strings.Split(string(want), "\n")
			for i := 0; i < len(got) || i < len(exp); i++ {
				g, e := "<missing>", "<missing>"
				if i < len(got) {
					g = got[i]
				}
				if i < len(exp) {
					e = exp[i]
				}
				if g != e {
					t.Errorf("line %d:\n got %s\nwant %s", i+1, g, e)
				}
			}
		})
	}
}
