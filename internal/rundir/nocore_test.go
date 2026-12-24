package rundir

import (
	"os/exec"
	"strings"
	"syscall"
	"testing"
)

func TestNoCoreDumps(t *testing.T) {
	var lim syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CORE, &lim); err != nil || lim.Max == 0 {
		t.Skip("the hard core limit is 0")
	}
	if err := NoCoreDumps(); err != nil {
		t.Fatal(err)
	}
	// A program that is started afterwards has it, and its crash is still a
	// crash.
	out, err := exec.Command("/bin/sh", "-c", "cat /proc/self/limits; kill -SEGV $$").Output()
	exit, ok := err.(*exec.ExitError)
	if !ok || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGSEGV || exit.Sys().(syscall.WaitStatus).CoreDump() {
		t.Errorf("the program ended with %v", err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if rest, found := strings.CutPrefix(line, "Max core file size"); found {
			if f := strings.Fields(rest); f[0] != "1" {
				t.Errorf("core file size %s, want 1", f[0])
			}
			return
		}
	}
	t.Errorf("no core limit in %q", out)
}
