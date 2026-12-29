//go:build !linux

package main

import (
	"os"
	"testing"
)

// openPTY is for the tests of programs for Linux, which run on Linux: the
// tests of the target for macOS (mac_test.go) are what runs elsewhere.
func openPTY(t *testing.T) (master, slave *os.File) {
	t.Helper()
	t.Skip("the pseudo-terminal is opened with Linux's calls")
	return nil, nil
}
