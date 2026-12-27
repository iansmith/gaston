package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSizeTIsUnsigned checks every header that defines size_t: gaston's
// built-in ones and those in libc/.
func TestSizeTIsUnsigned(t *testing.T) {
	const check = "_Static_assert((size_t)-1 > 0 && sizeof(size_t) == 8, \"size_t\");\n"
	sources := map[string]string{}
	for name, text := range allBuiltinHeaders() {
		sources["built-in "+name] = text
	}
	for _, name := range []string{"libc/stddef.h", "libc/stdint.h"} {
		text, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		sources[name] = string(text)
	}
	n := 0
	for name, text := range sources {
		if !strings.Contains(text, " size_t;") {
			continue
		}
		n++
		file := filepath.Join(t.TempDir(), "t.c")
		// <fcntl.h> has size_t for GNU programs only, as musl's does.
		if err := os.WriteFile(file, []byte("#define _GNU_SOURCE 1\n"+text+check), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := compileObjPath(file, filepath.Join(t.TempDir(), "t.o"), nil); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if n < 3 {
		t.Errorf("only %d headers define size_t", n)
	}
}
