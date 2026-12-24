package rundir

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// A harness writes programs and runs them, many at a time. A program that was
// just written cannot be started while any process holds it open for writing,
// and a fork that another goroutine made during the write holds the descriptor
// until it has executed. The kernel then says "text file busy", which failed a
// run of cmd/progtest:
//
//	progtest: sqlite-no-barrier: two runs of the gcc build differ: step 1
//	(./sqlite3 -batch test.db): gcc exit 1, gaston fork/exec ./sqlite3: text
//	file busy

// WriteExecutable writes an executable that no fork of this process inherits
// the descriptor of.
func WriteExecutable(path string, data []byte) error {
	// Held for reading, it keeps this process from forking.
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	return os.WriteFile(path, data, 0o755)
}

// busyWait bounds the pause between two attempts. The pauses double from 1 ms, so
// that they come to about 4 s in all.
const busyWait = 3 * time.Second

// Start starts the command that newCmd makes. While its program is busy it
// tries again, as the go command does with its test binaries: with a new
// command, for one that failed to start cannot be started again.
func Start(newCmd func() *exec.Cmd) (*exec.Cmd, error) {
	for pause := time.Millisecond; ; pause *= 2 {
		cmd := newCmd()
		err := cmd.Start()
		if !errors.Is(err, syscall.ETXTBSY) || pause > busyWait {
			return cmd, err
		}
		time.Sleep(pause)
	}
}

// Run starts the command as Start does and waits for it. The command is the
// one that ran, or the last that did not start.
func Run(newCmd func() *exec.Cmd) (*exec.Cmd, error) {
	cmd, err := Start(newCmd)
	if err == nil {
		err = cmd.Wait()
	}
	return cmd, err
}

// CombinedOutput runs the command as Run does and returns all that it wrote.
func CombinedOutput(newCmd func() *exec.Cmd) ([]byte, error) {
	var out bytes.Buffer
	_, err := Run(func() *exec.Cmd {
		cmd := newCmd()
		cmd.Stdout, cmd.Stderr = &out, &out
		return cmd
	})
	return out.Bytes(), err
}

// CannotStart reports that a command did not start for want of something here,
// which says nothing about the program: a harness must report it as its own
// failure and not as a result.
func CannotStart(err error) bool {
	for _, errno := range []syscall.Errno{syscall.ETXTBSY, syscall.EAGAIN, syscall.ENOMEM, syscall.EMFILE, syscall.ENFILE} {
		if errors.Is(err, errno) {
			return true
		}
	}
	return false
}
