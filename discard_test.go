package main

import (
	"debug/elf"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestDiscardRefs: which symbols an expression refers to whose value nothing
// uses. The table is gcc's, and GASTON_CHECK_GCC compares it with gcc again.
func TestDiscardRefs(t *testing.T) {
	table, err := os.ReadFile("testdata/discard/refs.txt")
	if err != nil {
		t.Fatal(err)
	}
	undefined := func(obj string) string {
		f, err := elf.Open(obj)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		syms, _ := f.Symbols()
		var out []string
		for _, s := range syms {
			if s.Section == elf.SHN_UNDEF && s.Name != "" {
				out = append(out, s.Name)
			}
		}
		slices.Sort(out)
		return strings.Join(out, " ")
	}
	dir, decls, rows := t.TempDir(), "", 0
	c, o := filepath.Join(dir, "t.c"), filepath.Join(dir, "t.o")
	for _, line := range strings.Split(strings.TrimSpace(string(table)), "\n") {
		if line[0] == '#' {
			continue
		} else if line[0] == '>' {
			decls += line[1:] + "\n"
			continue
		}
		i := strings.LastIndex(line, " ->")
		code, want := line[:i], strings.TrimSpace(line[i+3:])
		rows++
		src, whole := strings.CutPrefix(code, "@")
		if !whole {
			src = "int use(int a, int b) { int loc; int *lp = &loc; " + code + " return 0; }"
		}
		if err := os.WriteFile(c, []byte(decls+src+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := quietly(t, func() (err error) {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("%v", r)
				}
			}()
			return compileObjPath(c, o, nil)
		}); err != nil {
			t.Errorf("%s: %v", code, err)
		} else if got := undefined(o); got != want {
			t.Errorf("%s\n\trefers to %q, want %q", code, got, want)
		}
		if checkGcc() {
			requireInterop(t)
			if out, err := exec.Command("gcc", "-O0", "-fno-stack-protector", "-w", "-c", "-o", o, c).CombinedOutput(); err != nil {
				t.Errorf("%s: gcc: %s", code, out)
			} else if got := undefined(o); got != want {
				t.Errorf("%s\n\tgcc refers to %q, want %q", code, got, want)
			}
		}
	}
	if rows < 390 {
		t.Errorf("%d rows", rows)
	}
}

// TestDiscardEffects: what such an expression does is done, once and in its
// order.
func TestDiscardEffects(t *testing.T) {
	checkGccProgram(t, "testdata/discard/effects.want", "testdata/discard/effects.c")
}
