package main

// --param name=value tunes what GCC's optimizer does. gaston has nothing to
// tune: it takes the names GCC 13 has on AArch64 and does nothing with them or
// their values, and refuses any other, so that a configure script that asks
// which parameters the compiler has is answered as by GCC.

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"
)

// The names "gcc --help=params" lists, one a line.
//
//go:embed testdata/gccparams/names.txt
var gccParamNames string

// checkParam takes "name=value" of --param.
func checkParam(param string) error {
	name, value, assigned := strings.Cut(param, "=")
	if !assigned || !slices.Contains(strings.Fields(gccParamNames), name) {
		return fmt.Errorf("unrecognized command-line option '--param=%s'", param)
	}
	if value == "" {
		return fmt.Errorf("missing argument to '--param=%s='", name)
	}
	return nil
}
