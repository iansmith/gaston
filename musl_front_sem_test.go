package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// muslFrontSemIncludes is the musl include order used by the baseline sweep.
var muslFrontSemIncludes = []string{
	"musl/arch/aarch64",
	"musl/arch/generic",
	"musl/src/include",
	"musl/src/internal",
	"third-party/musl/overlay/generated",
	"musl/include",
}

// TestMuslFiles is an opt-in probe: MUSL_FILES is a space-separated list of
// paths under musl/src (or "all"); it prints the first error for each file.
func TestMuslFiles(t *testing.T) {
	list := os.Getenv("MUSL_FILES")
	if list == "" {
		t.Skip("set MUSL_FILES to a list of files under musl/src, or to 'all'")
	}
	var files []string
	if list == "all" {
		m1, _ := filepath.Glob("musl/src/*/*.c")
		m2, _ := filepath.Glob("musl/src/malloc/mallocng/*.c")
		for _, f := range append(m1, m2...) {
			if !strings.HasPrefix(f, "musl/src/complex/") {
				files = append(files, f)
			}
		}
	} else {
		for _, f := range strings.Fields(list) {
			files = append(files, filepath.Join("musl/src", f))
		}
	}
	for _, f := range files {
		fmt.Fprintf(os.Stderr, "FILE %s\n", f)
		class := compileOneForBucket(f, muslFrontSemIncludes, []string{"_XOPEN_SOURCE=700"})
		if class == "" {
			class = "ok"
		}
		fmt.Fprintf(os.Stderr, "RESULT %s: %s\n", f, class)
	}
}
