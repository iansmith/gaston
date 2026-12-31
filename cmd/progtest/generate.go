package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// A program whose build rules write some of its sources, with tools that
// they build first, does that in its generate function. It runs once for each
// of the two builds, before anything of the program is compiled, and gives
// both the same files: the tools are gcc's. What gaston makes of a tool is
// seen where the program lists it as a binary and runs it in a step.
type generator struct {
	src   string // the program's sources
	dir   string // the generated directory; every command runs in it
	tools string // what tool builds, and the commands' temporary files
	cc    string // gcc with the reference musl
	limit time.Duration
}

// toolFlags are what a tool is built with besides its own: for Linux.
var toolFlags = []string{"-static", "-w"}

// tool builds a tool of the given name. An argument is a flag, if it starts
// with "-", or a source file of the program; the generated directory is
// searched for headers.
func (g generator) tool(name string, args ...string) error {
	argv := slices.Concat(toolFlags, []string{"-I", g.dir, "-o", filepath.Join(g.tools, name)})
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			a = filepath.Join(g.src, a)
		}
		argv = append(argv, a)
	}
	return g.command("", g.cc, argv...)
}

// run runs a tool, as "./name", or a program of the machine. With out, its
// standard output is that file of the generated directory.
func (g generator) run(out string, argv ...string) error {
	name := argv[0]
	if rest, ok := strings.CutPrefix(name, "./"); ok {
		name = filepath.Join(g.tools, rest)
	}
	return g.command(out, name, argv[1:]...)
}

// source is the path of a file of the program.
func (g generator) source(name string) string { return filepath.Join(g.src, name) }

func (g generator) command(out, name string, args ...string) error {
	if err := os.MkdirAll(g.tools, 0o755); err != nil {
		return err
	}
	// The scripts of a package put their temporary files where TMPDIR says.
	o := execute(g.dir, g.limit, "", "env", slices.Concat([]string{"TMPDIR=" + g.tools, name}, args)...)
	if o.failed() {
		return fmt.Errorf("%s %s: %s: %s", filepath.Base(name), strings.Join(args, " "), o.describe(), clip(string(o.stderr)))
	}
	if out != "" {
		return os.WriteFile(filepath.Join(g.dir, out), o.stdout, 0o644)
	}
	return nil
}
