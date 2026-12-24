package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDefaultRuntimeAsMusl builds each program of testdata/runtime with the
// default runtime and, where its build is there, with musl's gcc. Both must
// print what stands beside it in its .out file, given its .in file, if any, on
// standard input.
func TestDefaultRuntimeAsMusl(t *testing.T) {
	requireProgRunner(t)
	bin := driverBin(t)
	archive, err := filepath.Abs(trackedArchive)
	if err != nil {
		t.Fatal(err)
	}
	musl, err := filepath.Abs("build/musl-ref/sysroot/bin/musl-gcc")
	if err != nil {
		t.Fatal(err)
	}
	programs, err := filepath.Glob("testdata/runtime/*.c")
	if err != nil {
		t.Fatal(err)
	}
	for _, program := range programs {
		base := strings.TrimSuffix(program, ".c")
		source, err := os.ReadFile(program)
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(base + ".out")
		if err != nil {
			t.Fatal(err)
		}
		input, err := os.ReadFile(base + ".in")
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		run := func(compiler string, flags []string, libs ...string) {
			dir := tree(t, map[string]string{"a.c": string(source)})
			got := runIn(t, dir, compiler, append(append(flags, "-o", "a", "a.c"), libs...)...)
			if got.status != 0 {
				t.Errorf("%s: %s: %s", program, compiler, got.stderr)
				return
			}
			cmd := progCmd(filepath.Join(dir, "a"))
			cmd.Dir = dir
			cmd.Stdin = strings.NewReader(string(input))
			out, err := cmd.Output()
			if err != nil || string(out) != string(want) {
				t.Errorf("%s built by %s: %v\n%swant:\n%s", program, compiler, err, out, want)
			}
		}
		run(bin, nil, archive)
		if _, err := os.Stat(musl); err == nil {
			run(musl, []string{"-w", "-static"})
		}
	}
}
