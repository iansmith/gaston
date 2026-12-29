package main

import (
	"bytes"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// stdioRuns runs a program with stdout and stderr apart, into one pipe and into
// one terminal.
func stdioRuns(t *testing.T, bin string) map[string]string {
	t.Helper()
	run := func(cmd *exec.Cmd) {
		cmd.Dir = t.TempDir()
		if err := cmd.Run(); err != nil {
			t.Fatalf("%s: %v", bin, err)
		}
	}
	var stdout, stderr, both bytes.Buffer
	cmd := progCmd(bin)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	run(cmd)
	cmd = progCmd(bin)
	cmd.Stdout, cmd.Stderr = &both, &both // one pipe, as after 2>&1
	run(cmd)

	master, slave := openPTY(t)
	cmd = progCmd(bin)
	cmd.Stdout, cmd.Stderr = slave, slave
	run(cmd)
	slave.Close()
	tty, _ := io.ReadAll(master) // ends in EIO, the slave being closed
	return map[string]string{"stdout": stdout.String(), "stderr": stderr.String(),
		"pipe": both.String(), "terminal": string(tty)}
}

// stdout and stderr are separate streams, buffered as C and glibc do it.
func TestRuntimeStderr(t *testing.T) {
	requireProgRunner(t)
	lib := buildLibgastonc(t)
	dir := t.TempDir()
	obj, bin := filepath.Join(dir, "p.o"), filepath.Join(dir, "p")
	if err := compileObjPath("testdata/rt_stderr.c", obj, nil); err != nil {
		t.Fatalf("compile: %v", err)
	}
	if err := link(bin, []string{obj, lib}); err != nil {
		t.Fatalf("link: %v", err)
	}
	errText := "err 1\nerr 2\nerr 3\nerr without newline"
	want := map[string]string{
		"stdout":   "out 1\nout 2\nout 3\n4\n",
		"stderr":   errText,
		"pipe":     "err 1\nerr 2\nout 1\nout 2\nout err 3\nerr without newline3\n4\n",
		"terminal": "out 1\nerr 1\nout 2\nerr 2\nout err 3\n3\n4\nerr without newline",
	}
	check := func(who string, got map[string]string) {
		for name, w := range want {
			if got[name] != w {
				t.Errorf("%s, %s: got %q, want %q", who, name, got[name], w)
			}
		}
	}
	check("gaston", stdioRuns(t, bin))

	if gcc, err := exec.LookPath("gcc"); err == nil && runsNatively() {
		ref := filepath.Join(dir, "ref")
		if out, err := exec.Command(gcc, "-O0", "-w", "-o", ref, "testdata/rt_stderr.c").CombinedOutput(); err != nil {
			t.Fatalf("gcc: %v\n%s", err, strings.TrimSpace(string(out)))
		}
		check("gcc", stdioRuns(t, ref))
	}
}
