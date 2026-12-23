package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"gaston/internal/muslsrc"
)

// gccPPJob is one source file to preprocess with both gaston and gcc.
type gccPPJob struct {
	file      string
	include   []string
	defines   []string
	strictAsm bool // as cmd/muslbuild compiles it
}

// TestPPTokensMatchGCC preprocesses every C file of the musl build and every C
// file of libc-test with gaston and with gcc -E, and compares the tokens. gcc
// gets gaston's predefined macros in place of its own, so that both take the
// same branches. testdata/pp_known_differences.txt lists the files that differ.
func TestPPTokensMatchGCC(t *testing.T) {
	if _, err := exec.LookPath("gcc"); err != nil {
		t.Skip("gcc not found")
	}
	for _, dir := range []string{"musl/src", "libc-test/src"} {
		if _, err := os.Stat(dir); err != nil {
			t.Skipf("vendored %s not present", dir)
		}
	}
	saved := useLongDouble64
	useLongDouble64 = true // as cmd/muslbuild does
	defer func() { useLongDouble64 = saved }()

	defer func() { cStd = gnu17 }()

	tmp := t.TempDir()
	jobs := muslPPJobs(t)
	diffs := comparePPJobs(t, tmp, jobs)

	// libc-test's Makefile passes -std=c99.
	cStd, _ = parseCStandard("c99")
	libcTest := libcTestPPJobs(t, tmp)
	diffs = append(diffs, comparePPJobs(t, tmp, libcTest, "-std=c99")...)
	jobs = append(jobs, libcTest...)

	known := knownPPDifferences(t)
	same := 0
	for i, job := range jobs {
		switch {
		case diffs[i] == "" && known[job.file]:
			t.Errorf("%s: listed as a known difference, but the tokens are the same", job.file)
		case diffs[i] == "":
			same++
		case !known[job.file]:
			t.Errorf("%s: %s", job.file, diffs[i])
		}
		delete(known, job.file)
	}
	for file := range known {
		t.Errorf("%s: listed as a known difference, but not one of the files compared", file)
	}
	t.Logf("%d of %d files have the same tokens", same, len(jobs))
}

// comparePPJobs returns the result of comparePP for each job. Every job has the
// same strictAsm, which selects the predefined macros that gcc gets.
func comparePPJobs(t *testing.T, tmp string, jobs []gccPPJob, gccArgs ...string) []string {
	t.Helper()
	pp := newPreprocessorStdInc(nil, nil, true)
	if jobs[0].strictAsm {
		pp.enableStrictAsm()
	}
	predef := filepath.Join(tmp, "predef.h")
	if err := os.WriteFile(predef, []byte(dumpMacros(pp)), 0o644); err != nil {
		t.Fatal(err)
	}
	gccArgs = append(gccArgs, "-undef", "-imacros", predef)

	diffs := make([]string, len(jobs))
	limit := make(chan struct{}, runtime.NumCPU())
	var wg sync.WaitGroup
	for i, job := range jobs {
		wg.Add(1)
		limit <- struct{}{}
		go func() {
			defer func() { <-limit; wg.Done() }()
			diffs[i] = comparePP(job, gccArgs)
		}()
	}
	wg.Wait()
	return diffs
}

// muslPPJobs returns the files that cmd/muslbuild compiles.
func muslPPJobs(t *testing.T) []gccPPJob {
	t.Helper()
	sel, err := muslsrc.Select("musl")
	if err != nil {
		t.Fatal(err)
	}
	var jobs []gccPPJob
	for _, f := range sel.Sources(muslsrc.Build) {
		jobs = append(jobs, gccPPJob{
			file:      "musl/" + f.Path,
			include:   muslsrc.IncludeDirs("musl", "third-party/musl/overlay"),
			defines:   muslsrc.Defines(f.Path),
			strictAsm: true,
		})
	}
	return jobs
}

// libcTestPPJobs returns the files of libc-test, with the macros its Makefile
// defines and with musl's public headers. It writes options.h into tmp.
func libcTestPPJobs(t *testing.T, tmp string) []gccPPJob {
	t.Helper()
	private := func(dir string) bool {
		return strings.HasPrefix(dir, filepath.Join("musl", "src"))
	}
	headers := slices.DeleteFunc(muslsrc.IncludeDirs("musl", "third-party/musl/overlay"), private)

	in, err := os.ReadFile("libc-test/src/common/options.h.in")
	if err != nil {
		t.Fatal(err)
	}
	text, err := gccPreprocess(string(in), headers, "-")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "options.h"), []byte(libcTestOptions(text)), 0o644); err != nil {
		t.Fatal(err)
	}

	files, err := filepath.Glob("libc-test/src/*/*.c")
	if err != nil {
		t.Fatal(err)
	}
	var jobs []gccPPJob
	for _, file := range files {
		defines := []string{"_POSIX_C_SOURCE=200809L", "_FILE_OFFSET_BITS=64"}
		if filepath.Base(filepath.Dir(file)) == "api" {
			defines = append(defines, "_XOPEN_SOURCE=700")
		}
		jobs = append(jobs, gccPPJob{
			file:    file,
			include: append([]string{tmp, "libc-test/src/common"}, headers...),
			defines: defines,
		})
	}
	return jobs
}

// libcTestOptions makes options.h from the preprocessed options.h.in as the awk
// script in libc-test's Makefile does: each option name, possibly followed by
// line ends, stands before the value unistd.h gives it.
func libcTestOptions(text string) string {
	_, text, _ = strings.Cut(text, "optiongroups_unistd_end")
	_, text, _ = strings.Cut(text, "\n")
	var out strings.Builder
	name := ""
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasPrefix(line, "#") {
			continue
		}
		if name == "" {
			name = fields[0]
			if len(fields) == 1 {
				continue
			}
		}
		fmt.Fprintf(&out, "#define %s %s\n", name, fields[len(fields)-1])
		name = ""
	}
	return out.String()
}

// comparePP returns "" if gaston and gcc make the same tokens of a file, or
// else a description of the first difference. An error of either is one.
func comparePP(job gccPPJob, gccArgs []string) string {
	src, err := os.ReadFile(job.file)
	if err != nil {
		return err.Error()
	}
	pp := newPreprocessorStdInc(job.include, job.defines, true)
	if job.strictAsm {
		pp.enableStrictAsm()
	}
	text, err := pp.Preprocess(string(src), job.file)
	if err != nil {
		return "gaston: " + err.Error()
	}

	args := slices.Clone(gccArgs)
	for _, d := range job.defines {
		args = append(args, "-D", d)
	}
	gccText, err := gccPreprocess("", job.include, append(args, job.file)...)
	if err != nil {
		return err.Error()
	}

	got, want := splitTokens(text), splitTokens(gccText)
	if slices.Equal(got, want) {
		return ""
	}
	i := 0
	for i < len(got) && i < len(want) && got[i] == want[i] {
		i++
	}
	around := func(toks []string) string {
		return strings.Join(toks[max(0, i-4):min(len(toks), i+10)], " ")
	}
	return fmt.Sprintf("tokens differ from gcc's\ngaston: %s\ngcc:    %s", around(got), around(want))
}

// gccPreprocess runs gcc -E and returns what it prints.
func gccPreprocess(stdin string, include []string, args ...string) (string, error) {
	all := []string{"-x", "c", "-E", "-P", "-w", "-nostdinc"}
	for _, dir := range include {
		all = append(all, "-I", dir)
	}
	cmd := exec.Command("gcc", append(all, args...)...)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("gcc: %v\n%s", err, stderr.String())
	}
	return stdout.String(), nil
}

// tokenRE is written from C11 6.4 and not taken from the preprocessor, whose
// own idea of where a token ends is under test here.
var tokenRE = regexp.MustCompile(`(?:u8|[LuU])?"(?:\\.|[^"\\\n])*"` +
	`|(?:u8|[LuU])?'(?:\\.|[^'\\\n])*'` +
	`|\.?[0-9](?:[eEpP][+-]|[\w.])*` +
	`|[A-Za-z_$\x{80}-\x{10ffff}][\w$\x{80}-\x{10ffff}]*` +
	`|\.\.\.|<<=|>>=|->|\+\+|--|<<|>>|[<>=!*/%+\-&^|]=|&&|\|\||##|<:|:>|<%|%>|\S`)

// usualSpelling maps the other spellings of a token to the usual one: the two
// compilers print the one or the other.
var usualSpelling = map[string]string{"<:": "[", ":>": "]", "<%": "{", "%>": "}"}

// splitTokens returns the tokens of preprocessed text without the lines that
// are left for the compiler: line markers and pragmas.
func splitTokens(text string) []string {
	var toks []string
	for line := range strings.Lines(text) {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		for _, tok := range tokenRE.FindAllString(line, -1) {
			if usual, ok := usualSpelling[tok]; ok {
				tok = usual
			}
			toks = append(toks, tok)
		}
	}
	return toks
}

// dumpMacros returns the macros defined in p as #define directives, except for
// the dynamic ones, which gcc has as well.
func dumpMacros(p *preprocessor) string {
	var out strings.Builder
	for name, def := range p.defines {
		if def.dynamic != nil {
			continue
		}
		out.WriteString("#define " + name)
		if def.params != nil {
			params := slices.Clone(def.params)
			if def.variadic {
				last := &params[len(params)-1]
				if *last == "__VA_ARGS__" {
					*last = ""
				}
				*last += "..."
			}
			out.WriteString("(" + strings.Join(params, ",") + ")")
		}
		out.WriteString(" ")
		for _, tok := range def.body {
			out.WriteString(tok.ws)
			if tok.stringify {
				out.WriteString("#" + def.params[tok.param])
			} else {
				out.WriteString(tok.text)
			}
			if tok.paste {
				out.WriteString(" ## ")
			}
		}
		out.WriteString("\n")
	}
	return out.String()
}

// knownPPDifferences reads the list of files that are known to differ.
func knownPPDifferences(t *testing.T) map[string]bool {
	t.Helper()
	text, err := os.ReadFile("testdata/pp_known_differences.txt")
	if err != nil {
		t.Fatal(err)
	}
	known := make(map[string]bool)
	for line := range strings.Lines(string(text)) {
		line, _, _ = strings.Cut(line, "#")
		if line = strings.TrimSpace(line); line != "" {
			known[line] = true
		}
	}
	return known
}
