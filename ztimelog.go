//go:build timelog

package main

// Measures every run of the compiler. It is only in a build with the tag
// "timelog", and the harnesses build the compiler with "go build", so
//
//	GOFLAGS=-tags=timelog go run ./cmd/progtest
//	GOFLAGS=-tags=timelog go run ./cmd/buildsys -shards 4 -j 2
//
// measure every compile and link of a run. The harnesses give the compiler an
// environment of their own, so the file is not named by a variable: it is
// build/timelog.tsv of the checkout the compiler was built from, or what
// GASTON_TIMELOG names where that is set.
//
// The process starts itself again as a child, waits, and appends one line:
// wall seconds, user seconds, system seconds, peak memory in KiB, the exit
// status, the directory and the arguments, with tabs between.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

const timedChild = "GASTON_TIMED_CHILD"

func timeLogPath() string {
	if p := os.Getenv("GASTON_TIMELOG"); p != "" {
		return p
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok || !filepath.IsAbs(file) {
		return ""
	}
	return filepath.Join(filepath.Dir(file), "build", "timelog.tsv")
}

func init() {
	if os.Getenv(timedChild) != "" || strings.HasSuffix(os.Args[0], ".test") {
		return
	}
	log := timeLogPath()
	self, err := os.Executable()
	if log == "" || err != nil {
		return
	}
	cmd := exec.Command(self, os.Args[1:]...)
	cmd.Args[0] = os.Args[0]
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(), timedChild+"=1")
	start := time.Now()
	err = cmd.Run()
	wall := time.Since(start)
	code := 0
	if err != nil {
		code = 1
	}
	if st := cmd.ProcessState; st != nil {
		if c := st.ExitCode(); c >= 0 {
			code = c
		}
		rss := int64(0)
		if ru, ok := st.SysUsage().(*syscall.Rusage); ok {
			rss = ru.Maxrss
		}
		dir, _ := os.Getwd()
		line := fmt.Sprintf("%.3f\t%.3f\t%.3f\t%d\t%d\t%s\t%s\n", wall.Seconds(), st.UserTime().Seconds(),
			st.SystemTime().Seconds(), rss, code, dir, strings.Join(os.Args[1:], " "))
		if f, err := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			f.WriteString(line)
			f.Close()
		}
	}
	os.Exit(code)
}
