package main

import (
	"bytes"
	"debug/elf"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// TestArchiveDefinesEachNameOnce: no global name of the tracked libgastonc.a
// has two definitions, so which one a program gets does not depend on member
// order. Aliases, two names of one definition, are not two definitions.
func TestArchiveDefinesEachNameOnce(t *testing.T) {
	path := filepath.Join("third-party", "picolibc", "output", "lib", "libgastonc.a")
	members, _, err := archiveRead(path)
	if err != nil {
		t.Fatal(err)
	}
	where := map[string]string{} // name → the member that defines it
	for i, m := range members {
		f, err := elf.NewFile(bytes.NewReader(m.data))
		if err != nil {
			t.Fatalf("member %d (%s): %v", i, m.name, err)
		}
		syms, err := f.Symbols()
		if err != nil {
			t.Fatalf("member %d (%s): %v", i, m.name, err)
		}
		// Member names are cut short, so the number tells them apart.
		me := fmt.Sprintf("member %d (%s)", i, m.name)
		for _, s := range syms {
			if elf.ST_BIND(s.Info) != elf.STB_GLOBAL || s.Section == elf.SHN_UNDEF || s.Section == elf.SHN_COMMON {
				continue
			}
			if prev, ok := where[s.Name]; ok {
				t.Errorf("'%s' is defined in %s and in %s", s.Name, prev, me)
				continue
			}
			where[s.Name] = me
		}
	}
	if len(where) == 0 {
		t.Fatalf("%s: no definitions read", path)
	}
}

// TestArchiveMemberNamesAreUnique: every member of the tracked libgastonc.a has
// a name of its own, which says the source file, so ar x gives all of them back
// and a message naming a member names one.
func TestArchiveMemberNamesAreUnique(t *testing.T) {
	path := filepath.Join("third-party", "picolibc", "output", "lib", "libgastonc.a")
	members, _, err := archiveRead(path)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, m := range members {
		if seen[m.name] {
			t.Errorf("two members are named %s", m.name)
		}
		seen[m.name] = true
		if !strings.HasSuffix(m.name, ".o") {
			t.Errorf("member %q is not named after an object", m.name)
		}
	}
}
