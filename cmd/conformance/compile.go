package main

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// The compile-only suite, -compile: GCC's c-torture/compile tests, which have
// no program to run. A test passes when both compilers make an object file.

const compileTorture = "gcc/gcc/testsuite/gcc.c-torture/compile"

func collectCompile(corpus string) []testCase {
	var tests []testCase
	torture := filepath.Join(corpus, compileTorture)
	filepath.WalkDir(torture, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".c") {
			return nil
		}
		rel, _ := filepath.Rel(torture, path)
		src, err := os.ReadFile(path)
		check(err)
		dg := parseDg(string(src))
		tests = append(tests, testCase{
			name:    "gcc-compile/" + strings.TrimSuffix(filepath.ToSlash(rel), ".c"),
			sources: []string{path},
			cflags:  dg.flags,
			skip:    dg.skip,
			ignored: dg.ignored,
		})
		return nil
	})
	return tests
}

// decisions are gaston's messages that state a decision of the project, not a
// defect: a test that fails with one is SKIP-FEATURE. A message is matched
// only where it says what was decided, so that another error in the same
// program is still counted.
var decisions = []struct {
	message *regexp.Regexp
	reason  string
}{
	{regexp.MustCompile(`attribute 'vector_size' is not supported`), "GCC vector extension (vector_size)"},
	{regexp.MustCompile(`attribute 'scalar_storage_order' is not supported`), "GCC scalar_storage_order attribute"},
	// A template that the assembler refuses is one of another machine. The
	// decision on inline asm covers an output that an empty one leaves
	// undefined, and asm goto.
	{regexp.MustCompile(`: asm: unknown instruction`), "inline asm of another machine"},
	{regexp.MustCompile(`: inline asm with an empty template leaves output operand`), "inline asm: an output nothing writes"},
	{regexp.MustCompile(`: asm goto is not supported`), "asm goto"},
	// Run-time layout of a structure: about the size of the VLA support again,
	// and clang refuses the extension outright.
	{regexp.MustCompile(`a variable length array in a structure is a GNU extension`), "GNU variable length array in a structure"},
}

func decision(message string) (string, bool) {
	for _, d := range decisions {
		if d.message.MatchString(message) {
			return d.reason, true
		}
	}
	return "", false
}

var unknownOption = regexp.MustCompile(`unrecognized command-line option '([^']+)'`)

var abortLine = regexp.MustCompile(`^gaston: \d+ error\(s\), aborting`)

// gastonError is the first message of a failed compile. gaston's errors do not
// all say "error", so it is the first line that is neither a warning nor the
// count at the end.
func gastonError(o outcome) string {
	for _, line := range strings.Split(string(o.stderr), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.Contains(line, "warning:") && !abortLine.MatchString(line) {
			return clip(line)
		}
	}
	return firstError(o)
}

// ignoredByCompile says what of the corpus's directives and options a run did
// not honour.
func ignoredByCompile(tests []testCase, results []result) string {
	directives := map[string]int{}
	for _, t := range tests {
		for _, d := range t.ignored {
			directives[d]++
		}
	}
	options := map[string]int{}
	for _, r := range results {
		if list, ok := strings.CutPrefix(r.detail, refusedPrefix); ok && r.class == pass {
			for _, o := range strings.Fields(list) {
				options[o]++
			}
		}
	}
	count := func(m map[string]int) string {
		var parts []string
		for _, k := range slices.Sorted(maps.Keys(m)) {
			parts = append(parts, fmt.Sprintf("%s (%d)", k, m[k]))
		}
		return strings.Join(parts, ", ")
	}
	return "directives ignored: " + count(directives) +
		"\noptions gaston refuses, left out of tests that then passed: " + count(options) + "\n"
}

const refusedPrefix = "without the refused "

// compile judges one test of the compile-only suite.
func (cfg *config) compile(t testCase, dir string) result {
	if t.skip != "" {
		return result{t.name, skipRef, t.skip}
	}
	args := append([]string{"-c", "-O0", "-w", "-std=gnu11"}, t.cflags...)
	args = append(args, "-o", filepath.Join(dir, "ref.o"), t.sources[0])
	if o := execute(dir, compileTime, "gcc", args...); o.failed() {
		return result{t.name, skipRef, "gcc: " + firstError(o)}
	}

	flags := t.cflags
	var refused []string
	for {
		// The flags of the execute tests, and the test's own.
		args = append([]string{"-c", "-w", "-fpermissive", "-o", filepath.Join(dir, "t0.o")}, cfg.headers...)
		args = append(args, "-I", filepath.Dir(t.sources[0]))
		args = append(args, flags...)
		args = append(args, t.sources[0])
		o := execute(dir, compileTime, cfg.gaston, args...)
		if !o.failed() {
			detail := ""
			if len(refused) > 0 {
				detail = refusedPrefix + strings.Join(refused, " ")
			}
			return result{t.name, pass, detail}
		}
		// An option gaston does not have says nothing about the program:
		// leave it out, and note it.
		if m := unknownOption.FindSubmatch(o.stderr); m != nil {
			if i := slices.Index(flags, string(m[1])); i >= 0 {
				refused = append(refused, flags[i])
				flags = slices.Delete(slices.Clone(flags), i, i+1)
				continue
			}
		}
		message := gastonError(o)
		if o.timeout {
			message = "compiler timeout"
		}
		// A compile has no local paths in a baseline or a triage.
		message = strings.ReplaceAll(message, filepath.Dir(t.sources[0])+string(filepath.Separator), "")
		if reason, ok := decision(message); ok {
			return result{t.name, skipFeature, reason}
		}
		if reason, ok := cfg.skipList[t.name]; ok {
			return result{t.name, skipFeature, reason}
		}
		return result{t.name, compileFail, message}
	}
}
