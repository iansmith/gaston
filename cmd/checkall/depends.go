package main

import (
	"fmt"
	"os/exec"
	"strings"
)

// compilerInputs are the files that every stage's result depends on: the
// compiler's package with what it imports and embeds, its headers, and the C
// libraries it is checked with.
var compilerInputs = []string{
	":(glob)*.go", "go.mod", "internal/muslsrc", "libc", "macos", "testdata/gccopts", "testdata/gccparams",
	"third-party/musl/overlay", "third-party/picolibc/gaston-picolibc.patch", "third-party/picolibc/output",
}

// inputs are the pathspecs of what the result of a baseline depends on: the
// compiler's, and those of the stage that writes it. The harness of a suite of
// tests is not among them, so that a repair of one after a run does not void
// the run; a program's or a build system's result comes with its command,
// which also says how the program is built.
func inputs(to string) []string {
	specs := append([]string{}, compilerInputs...)
	switch {
	case strings.HasPrefix(to, conformanceDir):
		specs = append(specs, conformanceDir, ":(exclude,glob)"+conformanceDir+"results*.txt")
	case strings.HasPrefix(to, muslDir):
		// muslDir itself holds baselines.
		specs = append(specs, "third-party/musl", ":(exclude)"+muslDir)
	case strings.HasPrefix(to, programsDir):
		cmd := "cmd/progtest"
		if strings.HasPrefix(to, programsDir+"buildsys") {
			cmd = "cmd/buildsys"
		}
		specs = append(specs, cmd, "internal/rundir", programsDir)
		for _, baseline := range []string{"results.txt", "buildsys.txt", "buildsys-config.txt"} {
			specs = append(specs, ":(exclude)"+programsDir+baseline)
		}
	}
	// Tests and documents change no result.
	return append(specs, ":(exclude,glob)**/*_test.go", ":(exclude,glob)**/*.md")
}

// changedInputs lists the files that the result of the baseline to depends on
// and that differ between the two commits.
func changedInputs(root, from, head, to string) ([]string, error) {
	args := append([]string{"-C", root, "diff", "--name-only", "--no-renames", from, head, "--"}, inputs(to)...)
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("git diff %.10s %.10s: %w", from, head, err)
	}
	return strings.FieldsFunc(string(out), func(r rune) bool { return r == '\n' }), nil
}
