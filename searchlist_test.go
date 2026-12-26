package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestVerboseSearchList: -v lists the directories of #include as gcc does:
// in the order of the search, those that exist, each once. After them gcc
// has directories of its own.
func TestVerboseSearchList(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{"q/h": "", "i/h": "", "s/h": "", "after/h": "", "a.c": "int x;\n"})
	args := []string{"-v", "-E", "-nostdinc", "-iquote", "q", "-Ii", "-Inone", "-Ii", "-Is", "-isystem", "s", "-idirafter", "after", "a.c"}
	list := regexp.MustCompile(`(?s)#include "\.\.\." search starts here:.*End of search list\.\n`)
	for _, cc := range []string{bin, "gcc"} {
		if cc == "gcc" && os.Getenv("GASTON_CHECK_GCC") == "" {
			continue
		}
		got := runIn(t, dir, cc, args...)
		want := "#include \"...\" search starts here:\n q\n#include <...> search starts here:\n i\n s\n after\nEnd of search list.\n"
		if have := list.FindString(got.stderr); got.status != 0 || have != want {
			t.Errorf("%s: status %d, list %q, want %q", cc, got.status, have, want)
		}
	}
	if got := runIn(t, dir, bin, "-E"); got.status != 1 || !strings.Contains(got.stderr, "no input files") {
		t.Errorf("-E alone: status %d, %q", got.status, got.stderr)
	}
}
