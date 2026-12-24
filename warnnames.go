package main

import (
	_ "embed"
	"strings"
)

//go:embed testdata/gccopts/w.txt
var gccWarningList string

// gccWarnings are the names of gcc's -W options, those ending in "=" that take
// a value among them: an unknown name is an error, as it is for gcc.
var gccWarnings = func() map[string]bool {
	m := map[string]bool{}
	for _, line := range strings.Split(gccWarningList, "\n") {
		if line != "" && !strings.HasPrefix(line, "#") {
			m[line] = true
		}
	}
	return m
}()
