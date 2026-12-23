package main

// The command line, tested on the built gaston. With GASTON_CHECK_GCC set, gcc
// is run on the same files and must give the same answer.

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

var driverBuild struct {
	once sync.Once
	path string
	err  error
}

// driverBin builds gaston once for all the tests of the command line.
func driverBin(t *testing.T) string {
	t.Helper()
	driverBuild.once.Do(func() {
		driverBuild.path = filepath.Join(testTmp, "gaston-driver")
		if out, err := exec.Command("go", "build", "-o", driverBuild.path, ".").CombinedOutput(); err != nil {
			driverBuild.err = errors.New(err.Error() + "\n" + string(out))
		}
	})
	if driverBuild.err != nil {
		t.Fatalf("build: %v", driverBuild.err)
	}
	return driverBuild.path
}

func checkGcc() bool { return os.Getenv("GASTON_CHECK_GCC") != "" }

// ran is what a command did.
type ran struct {
	stdout, stderr string
	status         int
}

func runIn(t *testing.T, dir, name string, args ...string) ran {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("%s: %v", name, err)
	}
	return ran{stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()}
}

// tree writes files into a new directory.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func words(s string) string { return strings.Join(strings.Fields(s), " ") }

func TestDriverFreestanding(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{"a.c": "int hosted = __STDC_HOSTED__;\n"})
	for _, tt := range []struct{ args, want string }{
		{"", "int hosted = 1;"},
		{"-ffreestanding", "int hosted = 0;"},
		{"-ffreestanding -fhosted", "int hosted = 1;"},
		{"-fhosted -ffreestanding", "int hosted = 0;"},
		{"-ffreestanding -U__STDC_HOSTED__ -D__STDC_HOSTED__=7", "int hosted = 7;"},
	} {
		args := append(strings.Fields(tt.args), "-E", "-P", "a.c")
		got := runIn(t, dir, bin, args...)
		if got.status != 0 || words(got.stdout) != tt.want {
			t.Errorf("%q: got %q (%d) %s, want %q", tt.args, words(got.stdout), got.status, got.stderr, tt.want)
		}
		if checkGcc() {
			if gcc := runIn(t, dir, "gcc", args...); words(gcc.stdout) != tt.want {
				t.Errorf("%q: gcc prints %q, want %q", tt.args, words(gcc.stdout), tt.want)
			}
		}
	}
}
