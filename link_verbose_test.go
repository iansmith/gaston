package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestLinkVerbose: -Wl,--verbose links, and says who links and which archive
// members were taken. BusyBox's scripts/trylink passes it on its last link,
// for a file that it keeps beside the map.
func TestLinkVerbose(t *testing.T) {
	requireProgRunner(t)
	bin := driverBin(t)
	dir := tree(t, map[string]string{
		"main.c":   "int helper(void);\nint main(void) { return helper() - 4; }\n",
		"helper.c": "int helper(void) { return 4; }\n",
	})
	for _, args := range [][]string{{"-c", "main.c", "helper.c"}, {"-ar", "-o", "libh.a", "helper.o"}} {
		if got := runIn(t, dir, bin, args...); got.status != 0 {
			t.Fatalf("%v: %s", args, got.stderr)
		}
	}
	args := []string{"-o", "prog", "main.o", "libh.a", "-Wl,--warn-common", "-Wl,-Map,prog.map", "-Wl,--verbose"}
	got := runIn(t, dir, bin, args...)
	if got.status != 0 {
		t.Fatalf("status %d: %s", got.status, got.stderr)
	}
	if !strings.HasPrefix(got.stdout, "gaston built-in linker") {
		t.Errorf("stdout does not begin with who links: %q", got.stdout)
	}
	if !strings.Contains(got.stderr, "helper.o") {
		t.Errorf("stderr does not name the member taken: %q", got.stderr)
	}
	runOutput(t, filepath.Join(dir, "prog"))
	if checkGcc() {
		if gcc := runIn(t, dir, "gcc", args...); gcc.status != 0 || !strings.Contains(gcc.stdout, "helper.o") {
			t.Errorf("gcc: status %d: %s", gcc.status, gcc.stderr)
		}
	}
	// Without it the same link says nothing.
	if got := runIn(t, dir, bin, args[:len(args)-1]...); got.status != 0 || got.stdout+got.stderr != "" {
		t.Errorf("without --verbose: status %d, said %q %q", got.status, got.stdout, got.stderr)
	}
}
