package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestArchiveUnderAnyName: an archive is told by how it begins and not by its
// name, as GNU ld tells it. Kbuild writes the built-in.o of a directory that
// has no objects with "ar rcs built-in.o", an archive without members, and
// BusyBox links 29 of those.
func TestArchiveUnderAnyName(t *testing.T) {
	requireProgRunner(t)
	bin := driverBin(t)
	dir := tree(t, map[string]string{
		"main.c":           "int helper(void);\nint main(void) { return helper() - 4; }\n",
		"helper.c":         "int helper(void) { return 4; }\n",
		"other.c":          "int missing(void);\nint other(void) { return missing(); }\n",
		"empty/built-in.o": arFileMagic,
		"lib/.keep":        "",
		"notelf.o":         "!<arch",
	})
	for _, name := range []string{"main", "helper", "other"} {
		if got := runIn(t, dir, bin, "-c", name+".c"); got.status != 0 {
			t.Fatalf("%s.c: %s", name, got.stderr)
		}
	}
	// A member that nothing refers to is not linked, under this name too:
	// other.o has an undefined symbol.
	lib := filepath.Join(dir, "lib", "built-in.o")
	if err := archiveCreate(lib, []string{filepath.Join(dir, "helper.o"), filepath.Join(dir, "other.o")}); err != nil {
		t.Fatal(err)
	}
	inputs := []string{"main.o", "empty/built-in.o", "lib/built-in.o"}
	if got := runIn(t, dir, bin, append([]string{"-o", "prog"}, inputs...)...); got.status != 0 {
		t.Fatalf("driver: %s", got.stderr)
	}
	runOutput(t, filepath.Join(dir, "prog"))

	var paths []string
	for _, in := range inputs {
		paths = append(paths, filepath.Join(dir, in))
	}
	if err := link(filepath.Join(dir, "prog2"), paths); err != nil {
		t.Fatalf("linker: %v", err)
	}
	runOutput(t, filepath.Join(dir, "prog2"))

	if checkGcc() {
		if gcc := runIn(t, dir, "gcc", append([]string{"-o", "prog-gcc"}, inputs...)...); gcc.status != 0 {
			t.Errorf("gcc: %s", gcc.stderr)
		}
	}

	// What is neither is still reported, by its name.
	got := runIn(t, dir, bin, "-o", "prog3", "main.o", "notelf.o", "lib/built-in.o")
	if got.status == 0 || !strings.Contains(got.stderr, "notelf.o") {
		t.Errorf("notelf.o: status %d: %s", got.status, got.stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "prog3")); err == nil {
		t.Error("notelf.o: a program was written")
	}
}
