package rundir

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

func TestStartBusy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p")
	if err := WriteExecutable(path, []byte("#!/bin/sh\nexit 0\n")); err != nil {
		t.Fatal(err)
	}
	// A descriptor open for writing is what a racing fork leaves behind.
	held, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	tries := 0
	start := func(closeAt int) (*exec.Cmd, error) {
		tries = 0
		return Start(func() *exec.Cmd {
			if tries++; tries == closeAt {
				held.Close()
			}
			return exec.Command(path)
		})
	}
	// Never closed: the attempts end, and the error says whose it is.
	if _, err := start(0); !errors.Is(err, syscall.ETXTBSY) || !CannotStart(err) || tries < 2 {
		t.Errorf("held open: %v after %d tries", err, tries)
	}
	cmd, err := start(3)
	if err != nil || tries != 3 {
		t.Fatalf("closed before the third try: %v after %d tries", err, tries)
	}
	if err := cmd.Wait(); err != nil {
		t.Error(err)
	}
	if _, err := exec.Command(path + ".none").Output(); CannotStart(err) {
		t.Errorf("a missing program: %v", err)
	}
}
