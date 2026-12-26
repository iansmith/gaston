package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"syscall"
	"time"

	"gaston/internal/rundir"
)

// stackKiB is the stack limit runtest gives a test.
const stackKiB = 100

// runner runs test programs, through libc-test's runtest or, when gaston
// cannot build a working one, directly with the same time and stack limits.
type runner struct {
	runtest string // empty: run directly
	timeout time.Duration
	scratch string // parent of the per-test working directories
	objects string // if set, src in the working directory: where tests dlopen
}

type outcome struct {
	status Status
	signal string // CRASH only
}

// execution is what happened to the process the harness started.
type execution struct {
	exit     int
	signal   syscall.Signal
	timedOut bool
}

var runtestVerdict = regexp.MustCompile(`(?m)^FAIL .* \[(status \d+|signal ([^\]]+)|timed out)\]$`)

// classify turns a finished process into a status. Through runtest the process
// is the runner, whose report of the test is in the output.
func classify(e execution, output []byte, viaRuntest bool) outcome {
	switch {
	case e.timedOut:
		return outcome{status: Timeout}
	case e.signal != 0:
		return outcome{status: Crash, signal: e.signal.String()}
	case e.exit == 0:
		return outcome{status: Pass}
	}
	if viaRuntest {
		// The last verdict is runtest's; earlier ones are the test's text.
		if m := runtestVerdict.FindAllSubmatch(output, -1); m != nil {
			last := m[len(m)-1]
			switch {
			case string(last[1]) == "timed out":
				return outcome{status: Timeout}
			case len(last[2]) > 0:
				return outcome{status: Crash, signal: string(last[2])}
			}
		}
	}
	return outcome{status: Fail}
}

// run executes exe in a fresh empty directory and writes its output to log.
func (r *runner) run(exe, log string) (outcome, error) {
	if err := rundir.NoCoreDumps(); err != nil {
		return outcome{}, err
	}
	dir, err := os.MkdirTemp(r.scratch, "t")
	if err != nil {
		return outcome{}, err
	}
	defer os.RemoveAll(dir)
	if r.objects != "" {
		if err := os.Symlink(r.objects, filepath.Join(dir, "src")); err != nil {
			return outcome{}, err
		}
	}
	if err := os.MkdirAll(filepath.Dir(log), 0o755); err != nil {
		return outcome{}, err
	}
	// A file, not a pipe: a process the test leaves behind cannot hold us up.
	out, err := os.Create(log)
	if err != nil {
		return outcome{}, err
	}
	defer out.Close()

	limit := r.timeout
	var argv []string
	if r.runtest != "" {
		secs := max(int(r.timeout/time.Second), 1)
		argv = []string{r.runtest, "-t", strconv.Itoa(secs), exe}
		limit = time.Duration(secs)*time.Second + 5*time.Second // runtest acts first
	} else {
		argv = []string{"/bin/sh", "-c", `ulimit -s ` + strconv.Itoa(stackKiB) + ` && exec "$1"`, "sh", exe}
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd, err := rundir.Start(func() *exec.Cmd {
		cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
		cmd.Dir = dir
		cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + dir}
		cmd.Stdout, cmd.Stderr = out, out
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
		cmd.WaitDelay = time.Second
		return cmd
	})
	if rundir.CannotStart(err) {
		return outcome{}, fmt.Errorf("cannot start %s: %w", exe, err)
	}
	if err != nil {
		// A program the kernel rejects is a finding about that program.
		io.WriteString(out, err.Error()+"\n")
		return outcome{status: Crash, signal: "exec: " + errors.Unwrap(err).Error()}, nil
	}
	err = cmd.Wait()
	syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // stragglers
	e := execution{timedOut: ctx.Err() != nil}
	var ee *exec.ExitError
	switch {
	case errors.As(err, &ee):
		ws := ee.Sys().(syscall.WaitStatus)
		if ws.Signaled() {
			e.signal = ws.Signal()
		} else {
			e.exit = ws.ExitStatus()
		}
	case err != nil && !e.timedOut:
		return outcome{}, err
	}
	text, err := readHead(log, 1<<20)
	if err != nil {
		return outcome{}, err
	}
	return classify(e, text, r.runtest != ""), nil
}

func readHead(path string, n int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, n))
}

// headLines returns up to n non-empty lines of a file, each cut to a
// printable length.
func headLines(path string, n int) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(io.LimitReader(f, 1<<16))
	for len(out) < n && sc.Scan() {
		if s := sc.Text(); s != "" {
			q := strconv.Quote(clip(s, 160)) // test output may hold any bytes
			out = append(out, q[1:len(q)-1])
		}
	}
	return out
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}
