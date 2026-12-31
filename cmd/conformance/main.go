// conformance is a differential conformance harness: every program of the
// pinned corpora is built and run twice, once with gcc (the reference) and once
// with the gaston in this checkout, and the two runs are compared.
//
// Run it from the repository root after third-party/conformance/fetch.sh:
//
//	go run ./cmd/conformance
//	go run ./cmd/conformance -diff   # what changed since results.txt
//	go run ./cmd/conformance -libc musl   # against the gaston-built musl
//	go run ./cmd/conformance -compile     # gcc's compile-only tests
//	go run ./cmd/conformance -macos       # on a Mac: for macOS, against its cc
//
// See third-party/conformance/README.md.
package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"gaston/internal/muslsrc"
	"gaston/internal/rundir"
)

const (
	pass        = "PASS"
	skipRef     = "SKIP-REF"
	skipFeature = "SKIP-FEATURE"
	compileFail = "COMPILE-FAIL"
	linkFail    = "LINK-FAIL"
	crash       = "CRASH"
	timedOut    = "TIMEOUT"
	wrongOutput = "WRONG-OUTPUT"
	wrongExit   = "WRONG-EXIT"
)

var classes = []string{pass, skipRef, skipFeature, compileFail, linkFail, crash, timedOut, wrongOutput, wrongExit}

const (
	suiteDir    = "third-party/conformance"
	maxStdout   = 1 << 20
	stackBytes  = 512 << 20
	compileTime = 60 * time.Second
)

type testCase struct {
	name    string   // <corpus>/<name>, the key in results.txt
	sources []string // absolute paths; the first is the program
	cflags  []string // -D/-U/-I flags, given to both compilers
	gccOnly []string // other flags stated by the corpus, given to gcc only
	args    []string // program arguments
	skip    string   // compile-only: why the test is not for this target
	ignored []string // compile-only: directives not honoured
}

type result struct {
	name, class, detail string
}

type config struct {
	root     string
	ref      string   // the reference compiler
	refFlags []string // what it is given besides the flags of every test
	gaston   string
	headers  []string
	// A program is linked by linker, as linkMode, start, its objects,
	// archive.
	linker   string
	linkMode []string
	start    []string
	archive  string
	timeout  time.Duration
	keep     string
	skipList map[string]string
}

func main() {
	check(rundir.NoCoreDumps())
	var (
		jobs    = flag.Int("j", runtime.NumCPU(), "tests to run in parallel")
		runExpr = flag.String("run", "", "only run tests whose name matches this regexp")
		libc    = flag.String("libc", "picolibc", "C library to test against: picolibc or musl")
		out     = flag.String("o", "", "results file (default build/conformance/results[-musl].txt)")
		timeout = flag.Duration("timeout", 10*time.Second, "per-program run timeout")
		headers = flag.String("headers", "picolibc", "headers for gaston: picolibc (those matching the archive, -nostdinc) or builtin (gaston's defaults)")
		noBuild = flag.Bool("no-build", false, "reuse the gaston and archive of the last run that finished (build/conformance/last)")
		keep    = flag.String("keep", "", "keep each test's work directory under this directory")
		diff    = flag.Bool("diff", false, "compare with third-party/conformance/results.txt; exit 1 if any test got worse")
		compile = flag.Bool("compile", false, "run GCC's compile-only torture tests instead (results-compile.txt)")
		macos   = flag.Bool("macos", false, "on a Mac: test the target for macOS, gaston "+macTarget+", against the cc of the Mac and the library of the system (results-macos.txt)")
		ld      = flag.String("ld", "gaston", "with -macos, what links gaston's object files: gaston or apple, the linker of the cc of the Mac")
	)
	flag.Parse()

	root, err := os.Getwd()
	check(err)
	if _, err := os.Stat(filepath.Join(root, suiteDir)); err != nil {
		fatalf("run from the repository root: %v", err)
	}
	build := filepath.Join(root, "build", "conformance")
	check(os.MkdirAll(build, 0o755))

	// Each C library has its own results.
	var suffix string
	switch *libc {
	case "picolibc":
	case "musl":
		suffix = "-musl"
		if *headers != "picolibc" {
			fatalf("-headers does not apply to -libc musl")
		}
	default:
		fatalf("unknown -libc %q", *libc)
	}
	if *compile {
		if *libc != "picolibc" {
			fatalf("-compile has no program to link with a library")
		}
		suffix = "-compile"
	}
	skips := "skip-feature.txt"
	if *ld != "gaston" && !*macos {
		fatalf("-ld is for -macos")
	}
	if *macos {
		if suffix != "" {
			fatalf("-macos has the execution tests only, with the library of the system")
		}
		flag.Visit(func(f *flag.Flag) {
			if f.Name == "headers" {
				fatalf("-headers does not apply to -macos")
			}
		})
		if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
			fatalf("-macos requires darwin/arm64")
		}
		suffix, skips = "-macos", "skip-feature-macos.txt"
	}

	dir, held, err := rundir.New(build, *noBuild)
	if err != nil && *noBuild {
		fatalf("-no-build needs a previous run: %v", err)
	}
	check(err)
	defer held.Close()

	cfg := &config{
		root:     root,
		ref:      "gcc",
		gaston:   filepath.Join(dir, "gaston"),
		linkMode: []string{"-link"},
		timeout:  *timeout,
		skipList: readSkipList(filepath.Join(root, suiteDir, skips)),
	}
	cfg.linker = cfg.gaston
	if *keep != "" {
		cfg.keep, err = filepath.Abs(*keep)
		check(err)
	}
	if !*noBuild {
		mustRun(root, "go", "build", "-o", cfg.gaston, ".")
	}
	switch {
	case *macos:
		cfg.useMacOS(*ld)
	case *libc == "musl":
		cfg.useMusl(dir, !*noBuild, *jobs)
	default:
		cfg.usePicolibc(dir, !*noBuild, *headers)
	}

	gather := collect
	if *compile {
		gather = collectCompile
	}
	tests := gather(filepath.Join(root, suiteDir, "corpus"))
	if *runExpr != "" {
		re, err := regexp.Compile(*runExpr)
		check(err)
		var sel []testCase
		for _, t := range tests {
			if re.MatchString(t.name) {
				sel = append(sel, t)
			}
		}
		tests = sel
	}
	if len(tests) == 0 {
		fatalf("no tests; run %s/fetch.sh first", suiteDir)
	}

	// Test programs inherit this, so deep recursion does not depend on the
	// caller's ulimit.
	var lim syscall.Rlimit
	check(syscall.Getrlimit(syscall.RLIMIT_STACK, &lim))
	lim.Cur = min(uint64(stackBytes), lim.Max)
	check(syscall.Setrlimit(syscall.RLIMIT_STACK, &lim))

	// Read before the run, which -o may point at the same file.
	var tracked map[string]string
	if *diff {
		tracked = readResults(filepath.Join(root, suiteDir, "results"+suffix+".txt"))
	}

	start := time.Now()
	results := make([]result, len(tests))
	next := make(chan int)
	var wg sync.WaitGroup
	for range max(*jobs, 1) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				if *compile {
					results[i] = cfg.compileTest(tests[i])
				} else {
					results[i] = cfg.run(tests[i])
				}
			}
		}()
	}
	for i := range tests {
		next <- i
	}
	close(next)
	wg.Wait()

	sort.Slice(results, func(i, j int) bool { return results[i].name < results[j].name })
	if *out == "" {
		*out = filepath.Join(build, "results"+suffix+".txt")
	}
	var res, details bytes.Buffer
	for _, r := range results {
		fmt.Fprintf(&res, "%s %s\n", r.name, r.class)
		if r.class != pass {
			fmt.Fprintf(&details, "%s\t%s\t%s\n", r.name, r.class, r.detail)
		}
	}
	check(rundir.ReplaceFile(*out, res.Bytes()))
	detailsPath := filepath.Join(build, "details"+suffix+".tsv")
	check(rundir.ReplaceFile(detailsPath, details.Bytes()))
	check(rundir.Publish(build, dir))
	summarize(results)
	if *compile {
		fmt.Print(ignoredByCompile(tests, results))
	}
	fmt.Printf("%d tests in %s\nresults: %s\ndetails: %s\n", len(results),
		time.Since(start).Round(time.Second), *out, detailsPath)
	if *diff {
		if worse := compare(tracked, results, *runExpr == ""); worse > 0 {
			os.Exit(1)
		}
	}
}

// usePicolibc sets cfg to build programs for the default link mode, with the
// archive and headers of the run directory dir. It builds them unless told not
// to and they are there: the last run may have been a musl one.
func (cfg *config) usePicolibc(dir string, build bool, headers string) {
	cfg.archive = filepath.Join(dir, "libgastonc.a")
	picolibc := filepath.Join(dir, "picolibc")
	if build || !fileExists(cfg.archive) {
		mustRun(cfg.root, filepath.Join(cfg.root, "third-party/picolibc/build-native.sh"), "--keep", picolibc, cfg.archive)
	}
	switch headers {
	case "picolibc":
		cfg.headers = []string{"-nostdinc",
			"-I", filepath.Join(picolibc, "picolibc/libc/include"),
			"-I", filepath.Join(picolibc, "libm/include"),
			"-I", filepath.Join(cfg.root, "libc")}
	case "builtin":
		cfg.headers = []string{"-I", filepath.Join(cfg.root, "libc")}
	default:
		fatalf("unknown -headers %q", headers)
	}
}

// useMusl sets cfg to build programs against the gaston-built musl in the run
// directory dir, compiling them the way cmd/libctest does. It builds the
// library unless told not to and it is there.
func (cfg *config) useMusl(dir string, build bool, jobs int) {
	crt1, lib := filepath.Join(dir, "crt1.o"), filepath.Join(dir, "libmusl.a")
	if build || !fileExists(crt1) || !fileExists(lib) {
		mustRun(cfg.root, "go", "run", "./cmd/muslbuild", "-gaston", cfg.gaston, "-out", dir, "-j", strconv.Itoa(max(jobs, 1)))
	}
	cfg.headers = muslsrc.UserFlags(filepath.Join(cfg.root, "musl"),
		filepath.Join(cfg.root, "third-party", "musl", "overlay"))
	cfg.linkMode = []string{"-musl", "-link"}
	cfg.start = []string{crt1}
	cfg.archive = lib
}

// readResults reads a results file into test name → class.
func readResults(path string) map[string]string {
	data, err := os.ReadFile(path)
	check(err)
	m := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		if fields := strings.Fields(line); len(fields) == 2 {
			m[fields[0]] = fields[1]
		}
	}
	return m
}

// compare prints how results differ from the tracked classes and returns how
// many tests got worse: passed before and do not now, or, when the whole
// corpus ran, are gone from it.
func compare(tracked map[string]string, results []result, whole bool) int {
	var better, worse, other []string
	seen := map[string]bool{}
	for _, r := range results {
		seen[r.name] = true
		old, known := tracked[r.name]
		line := fmt.Sprintf("%s: %s -> %s", r.name, old, r.class)
		if r.detail != "" {
			line += " (" + r.detail + ")"
		}
		switch {
		case !known:
			other = append(other, fmt.Sprintf("%s: new, %s", r.name, r.class))
		case old == r.class:
		case r.class == pass:
			better = append(better, line)
		case old == pass:
			worse = append(worse, line)
		default:
			other = append(other, line)
		}
	}
	if whole {
		for name, old := range tracked {
			if !seen[name] {
				worse = append(worse, fmt.Sprintf("%s: %s -> not run", name, old))
			}
		}
	}
	for _, g := range []struct {
		title string
		lines []string
	}{{"changed, neither way", other}, {"better", better}, {"worse", worse}} {
		sort.Strings(g.lines)
		fmt.Printf("\n%s: %d\n", g.title, len(g.lines))
		for _, l := range g.lines {
			fmt.Println("  " + l)
		}
	}
	return len(worse)
}

func summarize(results []result) {
	counts := map[string]map[string]int{}
	var corpora []string
	for _, r := range results {
		c, _, _ := strings.Cut(r.name, "/")
		if counts[c] == nil {
			counts[c] = map[string]int{}
			corpora = append(corpora, c)
		}
		counts[c][r.class]++
	}
	fmt.Printf("%-14s", "class")
	for _, c := range corpora {
		fmt.Printf("%14s", c)
	}
	fmt.Println()
	for _, class := range classes {
		fmt.Printf("%-14s", class)
		for _, c := range corpora {
			fmt.Printf("%14d", counts[c][class])
		}
		fmt.Println()
	}
}

// ── corpora ──────────────────────────────────────────────────────────────

func collect(corpus string) []testCase {
	var tests []testCase

	// c-testsuite
	files, _ := filepath.Glob(filepath.Join(corpus, "c-testsuite/tests/single-exec/*.c"))
	for _, f := range files {
		tests = append(tests, testCase{
			name:    "c-testsuite/" + strings.TrimSuffix(filepath.Base(f), ".c"),
			sources: []string{f},
		})
	}

	// GCC c-torture execute, including ieee/. builtins/ is left out: each of
	// its programs links against GCC-specific helper files and checks which
	// library calls GCC's builtin expansion emits.
	torture := filepath.Join(corpus, "gcc/gcc/testsuite/gcc.c-torture/execute")
	filepath.WalkDir(torture, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == "builtins" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".c") {
			return nil
		}
		rel, _ := filepath.Rel(torture, path)
		t := testCase{
			name:    "gcc-torture/" + strings.TrimSuffix(filepath.ToSlash(rel), ".c"),
			sources: []string{path},
		}
		t.cflags, t.gccOnly = dgFlags(path)
		tests = append(tests, t)
		return nil
	})

	// tinycc tests2. "NN+_name.c" files are second translation units, not tests.
	dir := filepath.Join(corpus, "tinycc/tests/tests2")
	files, _ = filepath.Glob(filepath.Join(dir, "*.c"))
	for _, f := range files {
		base := strings.TrimSuffix(filepath.Base(f), ".c")
		num, rest, _ := strings.Cut(base, "_")
		if strings.HasSuffix(num, "+") || num == "" || num[0] < '0' || num[0] > '9' {
			continue
		}
		t := testCase{name: "tinycc/" + base, sources: []string{f}}
		if extra := filepath.Join(dir, num+"+_"+rest+".c"); fileExists(extra) {
			t.sources = append(t.sources, extra)
		}
		// Arguments and flags from tests/tests2/Makefile.
		switch num {
		case "31":
			t.args = []string{"arg1", "arg2", "arg3", "arg4", "arg5"}
		case "46":
			t.args = []string{`[^* ]*[:a:d: ]+\:\*-/: $`, f}
		case "76":
			t.gccOnly = []string{"-fdollars-in-identifiers"}
		}
		tests = append(tests, t)
	}
	return tests
}

var dgRe = regexp.MustCompile(`\{\s*dg-(?:additional-)?options\s+"([^"]*)"([^}]*(?:\{[^}]*\}[^}]*)*)\}`)

// dgFlags returns the flags a torture test states with dg-options or
// dg-additional-options. Lines restricted to a target other than this one are
// ignored.
func dgFlags(path string) (cflags, gccOnly []string) {
	src, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, m := range dgRe.FindAllStringSubmatch(string(src), -1) {
		if sel := m[2]; strings.Contains(sel, "target") &&
			!strings.Contains(sel, "aarch64") && !strings.Contains(sel, "*-*-*") {
			continue
		}
		for _, f := range strings.Fields(m[1]) {
			if strings.HasPrefix(f, "-D") || strings.HasPrefix(f, "-U") || f == "-fgnu89-inline" {
				cflags = append(cflags, f)
			} else {
				gccOnly = append(gccOnly, f)
			}
		}
	}
	return
}

// readSkipList parses "name<space>reason" lines.
func readSkipList(path string) map[string]string {
	m := map[string]string{}
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return m
	}
	check(err)
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, reason, _ := strings.Cut(line, " ")
		m[name] = strings.TrimSpace(reason)
	}
	check(sc.Err())
	return m
}

// ── one test ─────────────────────────────────────────────────────────────

// compileTest runs one test of the compile-only suite in a directory of its own.
func (cfg *config) compileTest(t testCase) result {
	dir, done := cfg.workDir(t)
	defer done()
	return cfg.compile(t, dir)
}

// workDir is where one test is built, and what removes it.
func (cfg *config) workDir(t testCase) (string, func()) {
	if cfg.keep != "" {
		dir := filepath.Join(cfg.keep, t.name)
		check(os.RemoveAll(dir))
		check(os.MkdirAll(dir, 0o755))
		return dir, func() {}
	}
	dir, err := os.MkdirTemp("", "conformance-*")
	check(err)
	return dir, func() { os.RemoveAll(dir) }
}

type outcome struct {
	stdout   []byte
	stderr   []byte
	exit     int
	signal   syscall.Signal
	timeout  bool
	startErr error
}

func (o outcome) failed() bool { return o.timeout || o.signal != 0 || o.startErr != nil || o.exit != 0 }

func (o outcome) describe() string {
	switch {
	case o.startErr != nil:
		return o.startErr.Error()
	case o.timeout:
		return "timeout"
	case o.signal != 0:
		return "signal: " + o.signal.String()
	}
	return fmt.Sprintf("exit %d", o.exit)
}

func (cfg *config) run(t testCase) result {
	dir, done := cfg.workDir(t)
	defer done()

	// Reference.
	refBin := filepath.Join(dir, "ref")
	args := slices.Concat(cfg.refFlags, []string{"-O0", "-w", "-std=gnu11"}, t.cflags)
	args = append(args, t.gccOnly...)
	args = append(args, "-o", refBin)
	args = append(args, t.sources...)
	args = append(args, "-lm", "-pthread")
	if o := execute(dir, compileTime, cfg.ref, args...); o.failed() {
		return result{t.name, skipRef, cfg.ref + ": " + firstError(o)}
	}
	ref := cfg.runProgram(dir, refBin, t.args)
	// A nonzero exit status is a legitimate expectation; dying is not.
	if ref.timeout || ref.signal != 0 || ref.startErr != nil {
		return result{t.name, skipRef, "reference run: " + ref.describe()}
	}

	r := cfg.runGaston(t, dir, ref)
	if reason, ok := cfg.skipList[t.name]; ok && r.class != pass {
		return result{t.name, skipFeature, reason}
	}
	return r
}

func (cfg *config) runGaston(t testCase, dir string, ref outcome) result {
	var objs []string
	for i, src := range t.sources {
		obj := filepath.Join(dir, fmt.Sprintf("t%d.o", i))
		args := append([]string{"-c", "-o", obj}, cfg.headers...)
		args = append(args, "-I", filepath.Dir(src))
		args = append(args, t.cflags...)
		args = append(args, src)
		o := execute(dir, compileTime, cfg.gaston, args...)
		if o.timeout {
			return result{t.name, compileFail, "compiler timeout"}
		}
		if o.failed() {
			return result{t.name, compileFail, firstError(o)}
		}
		objs = append(objs, obj)
	}

	bin := filepath.Join(dir, "gaston.bin")
	args := slices.Concat(cfg.linkMode, []string{"-o", bin}, cfg.start, objs)
	if cfg.archive != "" {
		args = append(args, cfg.archive)
	}
	o := execute(dir, compileTime, cfg.linker, args...)
	if o.failed() {
		if undef := undefinedSymbols(string(o.stderr), objs); undef != "" {
			return result{t.name, linkFail, undef}
		}
		return result{t.name, linkFail, firstError(o)}
	}

	got := cfg.runProgram(dir, bin, t.args)
	switch {
	case got.startErr != nil:
		return result{t.name, crash, got.startErr.Error()}
	case got.timeout:
		return result{t.name, timedOut, ""}
	case got.signal != 0:
		return result{t.name, crash, got.describe()}
	case got.exit != ref.exit:
		return result{t.name, wrongExit, fmt.Sprintf("want %d got %d", ref.exit, got.exit)}
	case !bytes.Equal(got.stdout, ref.stdout):
		return result{t.name, wrongOutput, firstDiff(ref.stdout, got.stdout)}
	}
	return result{t.name, pass, ""}
}

func (cfg *config) runProgram(dir, bin string, args []string) outcome {
	return execute(dir, cfg.timeout, bin, args...)
}

type capped struct{ bytes.Buffer }

func (c *capped) Write(p []byte) (int, error) {
	if room := maxStdout - c.Len(); room > 0 {
		c.Buffer.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

// execute runs a command in its own process group, so a timeout also kills
// whatever it forked.
func execute(dir string, timeout time.Duration, name string, args ...string) (o outcome) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var stdout, stderr capped
	cmd, err := rundir.Run(func() *exec.Cmd {
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Dir = dir
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "TMPDIR=" + dir, "LC_ALL=C"}
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
		cmd.WaitDelay = 2 * time.Second
		return cmd
	})
	if rundir.CannotStart(err) {
		fatalf("cannot start %s in %s: %v", name, dir, err)
	}
	o.stdout, o.stderr = stdout.Bytes(), stderr.Bytes()
	o.timeout = ctx.Err() != nil
	if cmd.ProcessState == nil {
		o.startErr = err
		return
	}
	if ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		o.signal = ws.Signal()
	} else {
		o.exit = cmd.ProcessState.ExitCode()
	}
	return
}

// ── reporting helpers ────────────────────────────────────────────────────

// firstError picks the line of a tool's output that best names its failure.
var undefinedSymbol = regexp.MustCompile(`(?m)^  '(.*)' \(referenced by (.*)\)$`)

// undefinedSymbols names the symbols the linker reported as undefined, each
// with the file that refers to it unless that is one of the test's objects.
// It returns "" if the link failed for another reason.
func undefinedSymbols(stderr string, objs []string) string {
	var names []string
	for _, m := range undefinedSymbol.FindAllStringSubmatch(stderr, -1) {
		name := m[1]
		if !slices.Contains(objs, m[2]) {
			name += " (from " + filepath.Base(m[2]) + ")"
		}
		names = append(names, name)
	}
	if names == nil {
		return ""
	}
	sort.Strings(names)
	return "undefined: " + strings.Join(slices.Compact(names), " ")
}

func firstError(o outcome) string {
	text := string(o.stderr) + string(o.stdout)
	var fallback string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "linker: ") {
			continue
		}
		if strings.HasPrefix(line, "panic:") || strings.HasPrefix(line, "fatal error:") ||
			strings.Contains(line, "error") {
			return clip(line)
		}
		if fallback == "" {
			fallback = line
		}
	}
	if fallback == "" {
		fallback = o.describe()
	}
	return clip(fallback)
}

func firstDiff(want, got []byte) string {
	w, g := strings.Split(string(want), "\n"), strings.Split(string(got), "\n")
	for i := 0; ; i++ {
		var a, b string
		if i < len(w) {
			a = w[i]
		}
		if i < len(g) {
			b = g[i]
		}
		if a != b || (i >= len(w) && i >= len(g)) {
			return clip(fmt.Sprintf("line %d: want %q got %q", i+1, a, b))
		}
	}
}

func clip(s string) string {
	s = strings.ReplaceAll(s, "\t", " ")
	if len(s) > 240 {
		s = s[:240] + "..."
	}
	return s
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func mustRun(dir, name string, args ...string) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	if err := cmd.Run(); err != nil {
		io.Copy(os.Stderr, &buf)
		fatalf("%s: %v", name, err)
	}
}

func check(err error) {
	if err != nil {
		fatalf("%v", err)
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "conformance: "+format+"\n", args...)
	os.Exit(1)
}
