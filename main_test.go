package main

import (
	"fmt"
	"os"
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
	libraryBuiltins() // parsing them sets the options for a moment: not beside a parallel test
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
