package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// runtime.go: where the default runtime is, without -musl: the headers of
// libc/ and the archive libgastonc.a. They are found from the executable, as
// the sysroot of -musl is, never from the working directory.

const (
	runtimeEnv     = "GASTON_RUNTIME"
	runtimeArchive = "libgastonc.a"
)

type defaultRuntime struct {
	headers, archive string   // "" if not found
	looked           []string // where the missing ones were looked for
}

// findRuntime looks in the directory that --sysroot or $GASTON_RUNTIME names,
// which holds libc/ and libgastonc.a. Without one it looks beside the
// executable and above it, as the repository has libc/ above build/gaston, and
// where an installed gaston keeps them, lib/gaston/.
func findRuntime(option string) defaultRuntime {
	var dirs []string
	switch env := os.Getenv(runtimeEnv); {
	case option != "":
		dirs = []string{option}
	case env != "":
		dirs = []string{env}
	default:
		exe, err := os.Executable()
		if err != nil {
			return defaultRuntime{looked: []string{err.Error()}}
		}
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		bin := filepath.Dir(exe)
		dirs = []string{bin, filepath.Join(filepath.Dir(bin), "lib", "gaston"), filepath.Dir(bin)}
	}
	var r defaultRuntime
	for _, dir := range dirs {
		if headers := filepath.Join(dir, "libc"); r.headers == "" && fileExists(filepath.Join(headers, "stddef.h")) {
			r.headers = headers
		}
		if archive := filepath.Join(dir, runtimeArchive); r.archive == "" && fileExists(archive) {
			r.archive = archive
		}
	}
	if r.headers == "" || r.archive == "" {
		r.looked = dirs
	}
	return r
}

// hint says what was not found, and where, for the end of a message about what
// may be missing because of it.
func (r defaultRuntime) hint(what string) string {
	return fmt.Sprintf("no %s found in %s; name the directory with --sysroot or $%s",
		what, strings.Join(r.looked, ", "), runtimeEnv)
}

// runtimeHint ends the message for a header that is not found, when there is no
// libc/ directory to have it.
var runtimeHint string

// useRuntime sets the header directory of the default runtime, and returns the
// archive to link with the program, "" for none, and what to add to a failed
// link.
func (o *options) useRuntime() (archive, linkHint string) {
	r := findRuntime(o.sysroot)
	defaultLibcDir = r.headers
	if r.headers == "" && !noStdInc {
		runtimeHint = r.hint("libc/ directory")
	}
	// -link takes what it is given, and so does a build with libraries of its
	// own. A command that names the archive gets no second one.
	given := slices.ContainsFunc(o.inputs, func(in string) bool { return filepath.Base(in) == runtimeArchive }) ||
		slices.Contains(o.libs, "gastonc")
	if !o.linking() || o.linkMode || o.noStdLib || o.noDefaultLibs || defaultLibs != "" || given {
		return "", ""
	}
	if r.archive == "" {
		return "", r.hint(runtimeArchive)
	}
	return r.archive, ""
}
