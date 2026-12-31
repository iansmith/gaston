package main

import (
	"fmt"
	"os"
	"runtime"
	"testing"
)

// testTmp is a directory private to this test process. Every object, archive
// and binary the tests write goes under it, so several test runs on one
// machine (parallel worktrees, CI shards) cannot overwrite each other's files.
var testTmp string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "gaston-test-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "gaston tests:", err)
		os.Exit(1)
	}
	testTmp = dir
	// The tests are about gaston on Linux, where a command that names no
	// target means Linux. On a Mac it means the Mac, and the variable
	// names another: TestMacOSDefaultTarget is about both.
	os.Unsetenv(targetVariable)
	if runtime.GOOS == "darwin" {
		os.Setenv(targetVariable, "aarch64-linux-gnu")
	}
	libraryBuiltins() // parsing them sets the options for a moment: not beside a parallel test
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
