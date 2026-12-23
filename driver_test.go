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

// Each directory has a header of the same name and one of its own, so the
// output tells which directory answered.
func TestDriverSearchOrder(t *testing.T) {
	bin := driverBin(t)
	files := map[string]string{"main.c": `#include <h.h>
#include "h.h"
#include <only_i.h>
#include <only_s.h>
#include <only_a.h>
#include "only_q.h"
#if __has_include(<only_q.h>)
int quote_dir_seen_by_angle;
#endif
`, "chain/n.h": "int n_first;\n#include_next <n.h>\n", "i/n.h": "int n_second;\n",
		"n.c": "#include <n.h>\n"}
	for _, d := range []string{"i", "s", "q", "a"} {
		files[d+"/h.h"] = "int h_" + d + ";\n"
		files[d+"/only_"+d+".h"] = "int only_" + d + ";\n"
	}
	dir := tree(t, files)
	rest := "int only_i; int only_s; int only_a; int only_q;"
	for _, tt := range []struct{ args, want string }{
		{"-Ii -isystem s -iquote q -idirafter a main.c", "int h_i; int h_q; " + rest},
		{"-idirafter a -iquote q -isystem s -Ii main.c", "int h_i; int h_q; " + rest},
		{"-iquoteq -isystems -idiraftera -Ii main.c", "int h_i; int h_q; " + rest},
		// -I of a system directory does not move it ahead.
		{"-Is -Ii -isystem s -iquote q -idirafter a main.c", "int h_i; int h_q; " + rest},
		{"-isystem i -Is -iquote q -idirafter a main.c", "int h_s; int h_q; " + rest},
		{"-idirafter i -isystem s -iquote q -idirafter a main.c", "int h_s; int h_q; " + rest},
		{"-isystem i -Ichain n.c", "int n_first; int n_second;"},
	} {
		args := append([]string{"-E", "-P", "-nostdinc"}, strings.Fields(tt.args)...)
		got := runIn(t, dir, bin, args...)
		if got.status != 0 || words(got.stdout) != tt.want {
			t.Errorf("%q: got %q (%d) %s, want %q", tt.args, words(got.stdout), got.status, got.stderr, tt.want)
		}
		if checkGcc() {
			if gcc := runIn(t, dir, "gcc", args...); words(gcc.stdout) != tt.want {
				t.Errorf("%q: gcc prints %q %s, want %q", tt.args, words(gcc.stdout), gcc.stderr, tt.want)
			}
		}
	}
}
