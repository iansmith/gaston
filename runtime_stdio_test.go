package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

// openPTY returns the two ends of a new pseudo-terminal that passes output
// through unchanged.
func openPTY(t *testing.T) (master, slave *os.File) {
	t.Helper()
	ioctl := func(f *os.File, req uintptr, arg unsafe.Pointer) {
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), req, uintptr(arg)); errno != 0 {
			t.Fatalf("ioctl %#x: %v", req, errno)
		}
	}
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pseudo-terminals: %v", err)
	}
	t.Cleanup(func() { master.Close() })
	var unlock, n int32
	ioctl(master, syscall.TIOCSPTLCK, unsafe.Pointer(&unlock))
	ioctl(master, syscall.TIOCGPTN, unsafe.Pointer(&n))
	slave, err = os.OpenFile("/dev/pts/"+strconv.Itoa(int(n)), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	var tio syscall.Termios
	ioctl(slave, syscall.TCGETS, unsafe.Pointer(&tio))
	tio.Oflag &^= syscall.OPOST
	ioctl(slave, syscall.TCSETS, unsafe.Pointer(&tio))
	return master, slave
}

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
