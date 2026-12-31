// Command progtest builds real programs twice, with gcc against the gcc-built
// reference musl and with gaston against the gaston-built one, runs a fixed
// workload with each and compares standard output, standard error, exit status
// and the files written, byte for byte.
//
// Run it from the repository root, after third-party/musl/fetch.sh,
// third-party/musl/reference.sh and third-party/programs/fetch.sh:
//
//	go run ./cmd/progtest
//	go run ./cmd/progtest -diff          # what changed since results.txt
//	go run ./cmd/progtest -run 'lua|zlib'
//
// On a Mac, -macos does the same for the target for macOS, with the cc of the
// Mac as the reference (macos.go).
//
// Every run works in a directory of its own, build/progtest/run.*, where it
// stays until the next run has finished; build/progtest/last names it. A run
// that does not finish leaves "last" as it was, so -no-build refuses a "last"
// whose compiler was built from other sources than the tree has now. See
// third-party/programs/README.md.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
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
	compileFail = "COMPILE-FAIL"
	linkFail    = "LINK-FAIL"
	crash       = "CRASH"
	wrongOutput = "WRONG-OUTPUT"
	timedOut    = "TIMEOUT"
)

const suiteDir = "third-party/programs"

// What a run for Linux has. forMacOS sets these for macOS (macos.go).
var (
	// refFlags are gcc's. Contraction to fused multiply-add is off: gaston
	// does not contract, and the results of the two must be the same bytes.
	refFlags = []string{"-static", "-std=gnu17", "-O0", "-w", "-ffp-contract=off"}
	// refName is what a message calls the reference, and baseline the
	// tracked results, a file of suiteDir.
	refName  = "gcc"
	baseline = "results.txt"
	macos    bool
)

type config struct {
	root, dir string // the repository and this run's directory
	gaston    string
	target    []string // what gaston is given for the target and its headers
	musl      string   // muslbuild's outputs
	refCC     string
	compile   time.Duration
	timeout   time.Duration
	jobs      chan struct{}
}

type result struct {
	name, class string
	details     []string // one line for each thing that went wrong
}

func main() {
	check(rundir.NoCoreDumps())
	var (
		jobs    = flag.Int("j", runtime.NumCPU(), "compiles to run in parallel")
		runExpr = flag.String("run", "", "only run programs whose name matches this regexp")
		out     = flag.String("o", "", "results file (default build/progtest/results.txt)")
		timeout = flag.Duration("timeout", 2*time.Minute, "time limit for one step of a workload")
		compile = flag.Duration("compile-timeout", 10*time.Minute, "time limit for one compile or link")
		noBuild = flag.Bool("no-build", false, "reuse the gaston and library of the last run that finished")
		diff    = flag.Bool("diff", false, "compare with third-party/programs/results.txt, or with -macos results-macos.txt; exit 1 if any program got worse")
	)
	flag.BoolVar(&macos, "macos", false, "on a Mac: build for macOS with gaston "+macTarget+", using the cc of the Mac as reference")
	objects := flag.String("objects", "", "build with gaston only, run nothing, and write a digest of every object and binary to this `file`, to compare hosts (see cmd/hostcheck)")
	flag.Parse()
	if macos {
		if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
			fatalf("-macos requires darwin/arm64")
		}
		forMacOS()
	}

	root, err := os.Getwd()
	check(err)
	if _, err := os.Stat(filepath.Join(root, suiteDir, "fetch.sh")); err != nil {
		fatalf("run from the repository root: %v", err)
	}
	build := filepath.Join(root, "build", "progtest")
	check(os.MkdirAll(build, 0o755))
	// -no-build copies from the last run into a new one, so that one stays
	// as it was.
	var last string
	if *noBuild {
		d, held, err := rundir.New(build, true)
		if err != nil {
			fatalf("-no-build needs a previous run: %v", err)
		}
		defer held.Close()
		last = d
	}
	dir, held, err := rundir.New(build, false)
	check(err)
	defer held.Close()

	cfg := &config{
		root: root, dir: dir,
		gaston: filepath.Join(dir, "gaston"),
		// The program's include directories come before musl's, as in
		// cmd/libctest.
		target:  muslsrc.UserFlags(filepath.Join(root, "musl"), filepath.Join(root, "third-party", "musl", "overlay")),
		musl:    filepath.Join(dir, "musl"),
		refCC:   filepath.Join(root, "build", "musl-ref", "sysroot", "bin", "musl-gcc"),
		compile: *compile, timeout: *timeout,
		jobs: make(chan struct{}, max(*jobs, 1)),
	}
	// What -no-build takes over from the last run.
	kept := []string{"gaston", "musl/crt1.o", "musl/libmusl.a", stampFile}
	list := programs
	if macos {
		cfg.refCC, cfg.target = macCC, []string{macTarget}
		kept, list = []string{"gaston", stampFile}, macPrograms
	} else if *objects != "" {
		cfg.refCC = "gcc" // for the tools that write sources; any host's does
	} else if _, err := os.Stat(cfg.refCC); err != nil {
		fatalf("run third-party/musl/reference.sh first: %v", err)
	}
	var selected []program
	for _, p := range list() {
		if ok, err := regexp.MatchString(*runExpr, p.name); err != nil {
			fatalf("-run: %v", err)
		} else if ok {
			if _, err := os.Stat(filepath.Join(root, suiteDir, "src", p.dir)); err != nil {
				fatalf("run %s/fetch.sh first: %v", suiteDir, err)
			}
			selected = append(selected, p)
		}
	}
	if len(selected) == 0 {
		fatalf("no program matches %q", *runExpr)
	}
	// Read before the run, which -o may point at the same file.
	var tracked map[string]string
	if *diff {
		tracked = readResults(filepath.Join(root, suiteDir, baseline))
	}

	// A run that stops early, by a failure or a panic, publishes nothing, so
	// "last" may be older than the tree: -no-build takes it only if its
	// compiler was built from the sources as they are now.
	stamp, err := sourceStamp(root)
	check(err)
	if *noBuild {
		if err := reusable(last, stamp); err != nil {
			fatalf("-no-build: %v; run once without -no-build", err)
		}
		check(os.MkdirAll(cfg.musl, 0o755))
		for _, name := range kept {
			data, err := os.ReadFile(filepath.Join(last, name))
			check(err)
			check(rundir.WriteExecutable(filepath.Join(dir, name), data))
		}
	} else {
		mustRun(root, "go", "build", "-o", cfg.gaston, ".")
		if !macos {
			mustRun(root, "go", "run", "./cmd/muslbuild", "-gaston", cfg.gaston, "-out", cfg.musl, "-j", strconv.Itoa(max(*jobs, 1)))
		}
		// Written last, and only if the sources are still those read above.
		if after, err := sourceStamp(root); err != nil || after != stamp {
			fatalf("the compiler's sources changed while they were built (%v)", err)
		}
		check(writeStamp(dir, stamp, revision(root), time.Now()))
	}

	if *objects != "" {
		check(os.WriteFile(*objects, cfg.digests(selected), 0o644))
		return
	}

	start := time.Now()
	results := make([]result, len(selected))
	var wg sync.WaitGroup
	for i, p := range selected {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = cfg.test(p)
		}()
	}
	wg.Wait()
	slices.SortFunc(results, func(a, b result) int { return strings.Compare(a.name, b.name) })

	if *out == "" {
		*out = filepath.Join(build, "results.txt")
	}
	var res, details bytes.Buffer
	for _, r := range results {
		fmt.Fprintf(&res, "%s %s\n", r.name, r.class)
		for _, d := range r.details {
			fmt.Fprintf(&details, "%s\t%s\n", r.name, d)
		}
	}
	check(rundir.ReplaceFile(*out, res.Bytes()))
	detailsPath := filepath.Join(build, "details.tsv")
	check(rundir.ReplaceFile(detailsPath, details.Bytes()))
	check(rundir.Publish(build, dir))
	fmt.Print(res.String())
	fmt.Printf("%d programs in %s\nresults: %s\ndetails: %s\nbinaries and outputs: %s\n",
		len(results), time.Since(start).Round(time.Second), *out, detailsPath, dir)
	if *diff {
		if worse := compare(tracked, results, *runExpr == ""); worse > 0 {
			os.Exit(1)
		}
	}
}

// ── one program ──────────────────────────────────────────────────────────

// test builds and runs one program with both compilers. A failure of the
// reference is a fault of the harness or of the machine, not a result.
func (cfg *config) test(p program) result {
	src := filepath.Join(cfg.root, suiteDir, "src", p.dir)
	base := filepath.Join(cfg.dir, p.name)

	ref := cfg.build(p, src, filepath.Join(base, "ref"), false)
	if len(ref.failures) > 0 {
		fatalf("%s: the %s build failed: %s", p.name, refName, strings.Join(ref.failures, "\n"))
	}
	// The reference runs twice: a workload whose output varies tests
	// nothing.
	want := cfg.workload(p, false, src, ref.work)
	again := cfg.workload(p, false, src, filepath.Join(base, "ref-again", "work"), ref.work)
	for _, run := range []ran{want, again} {
		for i, o := range run.steps {
			if o.startErr != nil {
				fatalf("%s: step %d (%s) of the %s build could not be started: %v",
					p.name, i+1, strings.Join(p.steps[i].argv, " "), refName, o.startErr)
			}
		}
	}
	if d := differences(p, want, again); len(d) > 0 {
		fatalf("%s: two runs of the %s build differ: %s", p.name, refName, strings.Join(d[0:1], ""))
	}
	var unexpected []string
	for i, o := range want.steps {
		// A step that fails by accident would be matched by a gaston build
		// that fails the same way, having checked nothing.
		if o.timeout || o.signal != 0 || o.startErr != nil || (o.exit != 0) != p.steps[i].fails {
			unexpected = append(unexpected, fmt.Sprintf("step %d (%s) of the %s build: %s\n%s", i+1,
				strings.Join(p.steps[i].argv, " "), refName, o.describe(), clip(string(o.stderr))))
		}
	}
	if len(unexpected) > 0 {
		fatalf("%s: %s", p.name, strings.Join(unexpected, "\n"))
	}

	g := cfg.build(p, src, filepath.Join(base, "gaston"), true)
	if len(g.failures) > 0 {
		return result{p.name, g.class, g.failures}
	}
	got := cfg.workload(p, true, src, g.work)
	r := result{name: p.name, class: pass}
	for i, o := range got.steps {
		class := ""
		switch {
		case o.timeout:
			class = timedOut
		case o.signal != 0 || o.startErr != nil:
			class = crash
		case p.steps[i].links && o.exit != 0:
			class = linkFail
		}
		if d := stepDifference(want.steps[i], o); d != "" || class != "" {
			if class == "" {
				class = wrongOutput
			}
			if r.class == pass {
				r.class = class
			}
			r.details = append(r.details, fmt.Sprintf("%s\tstep %d (%s): %s", class, i+1, strings.Join(p.steps[i].argv, " "), d))
		}
	}
	for _, name := range p.outputs {
		if d := fileDifference(refName, "gaston", want.files[name], got.files[name]); d != "" {
			if r.class == pass {
				r.class = wrongOutput
			}
			r.details = append(r.details, fmt.Sprintf("%s\tfile %s: %s", wrongOutput, name, d))
		}
	}
	return r
}

type built struct {
	work     string // holds the binaries, and is where they run
	class    string // of the first failure
	failures []string
}

// build compiles every source of a program once and links its binaries.
func (cfg *config) build(p program, src, dir string, useGaston bool) built {
	b := built{work: filepath.Join(dir, "work")}
	objDir := filepath.Join(dir, "obj")
	genDir := filepath.Join(dir, "gen")
	check(os.MkdirAll(objDir, 0o755))
	check(os.MkdirAll(genDir, 0o755))
	ours := filepath.Join(cfg.root, suiteDir, "workloads")
	// locate is where a file of the program list is.
	locate := func(name string) string {
		if rest, ok := strings.CutPrefix(name, "ours/"); ok {
			return filepath.Join(ours, rest)
		}
		if rest, ok := strings.CutPrefix(name, "gen/"); ok || name == "gen" {
			return filepath.Join(genDir, strings.TrimPrefix(rest, "gen"))
		}
		return filepath.Join(src, name)
	}
	for to, from := range p.gen {
		data, err := os.ReadFile(locate(from))
		check(err)
		check(os.WriteFile(filepath.Join(genDir, to), data, 0o644))
	}
	if p.generate != nil {
		g := generator{src: src, dir: genDir, tools: filepath.Join(dir, "tools"), cc: cfg.refCC, limit: cfg.compile}
		if err := p.generate(g); err != nil {
			fatalf("%s: generating sources: %v", p.name, err)
		}
	}
	expand := func(pattern string) []string {
		if !strings.Contains(pattern, "*") {
			return []string{pattern}
		}
		files, err := filepath.Glob(locate(pattern))
		check(err)
		if len(files) == 0 {
			fatalf("%s: no file matches %s", p.name, pattern)
		}
		var out []string
		for _, f := range files {
			rel, err := filepath.Rel(src, f)
			check(err)
			out = append(out, rel)
		}
		return out
	}
	check(os.MkdirAll(b.work, 0o755))

	var sources []string
	seen := map[string]bool{}
	linked := map[string][]string{} // binary → its sources
	for _, bin := range p.bins {
		for _, pattern := range bin.sources {
			for _, s := range expand(pattern) {
				linked[bin.name] = append(linked[bin.name], s)
				if !seen[s] {
					seen[s] = true
					sources = append(sources, s)
				}
			}
		}
	}
	object := func(s string) string {
		return filepath.Join(objDir, strings.NewReplacer("../", "", "/", "__").Replace(filepath.Clean(s))+".o")
	}
	var common []string
	for _, inc := range p.incs {
		common = append(common, "-I", locate(inc))
	}
	common = append(common, p.cflags...)

	outcomes := make([]outcome, len(sources))
	var wg sync.WaitGroup
	for i, s := range sources {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cfg.jobs <- struct{}{}
			defer func() { <-cfg.jobs }()
			cc, args := cfg.refCC, slices.Clone(refFlags)
			args = append(args, common...)
			if useGaston {
				cc, args = cfg.gaston, slices.Concat(common, cfg.target)
			}
			args = append(args, "-c", "-o", object(s), locate(s))
			outcomes[i] = execute(objDir, cfg.compile, "", cc, args...)
		}()
	}
	wg.Wait()
	fail := func(class, detail string) {
		if b.class == "" {
			b.class = class
		}
		b.failures = append(b.failures, class+"\t"+strings.ReplaceAll(detail, cfg.root+"/", ""))
	}
	for i, o := range outcomes {
		if o.failed() {
			fail(compileFail, sources[i]+": "+firstError(o))
		}
	}
	if len(b.failures) > 0 {
		return b
	}

	for _, bin := range p.bins {
		var objs []string
		for _, s := range linked[bin.name] {
			objs = append(objs, object(s))
		}
		o := cfg.link(useGaston, objDir, filepath.Join(b.work, bin.name), objs)
		if o.failed() {
			fail(linkFail, bin.name+": "+firstError(o))
		}
	}
	return b
}

// link makes a static binary of objects with the linker and the C library of
// one of the two builds. For macOS the library is the system's, and nothing
// is static.
func (cfg *config) link(useGaston bool, dir, out string, objs []string) outcome {
	if useGaston && macos {
		return execute(dir, cfg.compile, "", cfg.gaston, slices.Concat(cfg.target, []string{"-o", out}, objs)...)
	}
	if useGaston {
		args := []string{"-musl", "-link", "-o", out, filepath.Join(cfg.musl, "crt1.o")}
		args = append(append(args, objs...), filepath.Join(cfg.musl, "libmusl.a"))
		return execute(dir, cfg.compile, "", cfg.gaston, args...)
	}
	args := append(slices.Clone(refFlags), "-o", out)
	args = append(append(args, objs...), "-lm", "-pthread")
	return execute(dir, cfg.compile, "", cfg.refCC, args...)
}

// ran is what a workload did.
type ran struct {
	steps []outcome
	files map[string][]byte // p.outputs; nil for one that was not written
}

// workload sets up work and runs the steps in it. With binaries, work is new
// and gets a copy of those. useGaston says whose linker a step that links has.
func (cfg *config) workload(p program, useGaston bool, src, work string, binaries ...string) ran {
	check(os.MkdirAll(work, 0o755))
	for _, from := range binaries {
		for _, bin := range p.bins {
			data, err := os.ReadFile(filepath.Join(from, bin.name))
			check(err)
			check(rundir.WriteExecutable(filepath.Join(work, bin.name), data))
		}
	}
	if p.setup != nil {
		check(p.setup(src, filepath.Join(cfg.root, suiteDir, "workloads"), work))
	}
	r := ran{files: map[string][]byte{}}
	for _, s := range p.steps {
		var stdin string
		if s.stdin != "" {
			stdin = filepath.Join(work, s.stdin)
		}
		var o outcome
		if s.links {
			o = cfg.link(useGaston, work, s.argv[1], s.argv[2:])
		} else {
			o = execute(work, cfg.timeout, stdin, s.argv[0], s.argv[1:]...)
		}
		if s.save != "" {
			check(os.WriteFile(filepath.Join(work, s.save), o.stdout, 0o644))
			o.stdout = nil // compared as a file
		}
		r.steps = append(r.steps, o)
	}
	for _, name := range p.outputs {
		data, err := os.ReadFile(filepath.Join(work, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		check(err)
		r.files[name] = append([]byte{}, data...)
	}
	return r
}

func differences(p program, want, got ran) []string {
	var out []string
	for i := range want.steps {
		if d := namedDifference("first run", "second run", want.steps[i], got.steps[i]); d != "" {
			out = append(out, fmt.Sprintf("step %d (%s): %s", i+1, strings.Join(p.steps[i].argv, " "), d))
		}
	}
	for _, name := range p.outputs {
		if d := fileDifference("first run", "second run", want.files[name], got.files[name]); d != "" {
			out = append(out, "file "+name+": "+d)
		}
	}
	return out
}

// stepDifference says how two runs of a step differ; empty if they do not.
func stepDifference(want, got outcome) string {
	return namedDifference(refName, "gaston", want, got)
}

// namedDifference is stepDifference of runs that are called first and second.
func namedDifference(first, second string, want, got outcome) string {
	switch {
	case want.describe() != got.describe():
		d := first + " " + want.describe() + ", " + second + " " + got.describe()
		if len(got.stderr) > 0 {
			d += "; stderr: " + clip(string(got.stderr))
		}
		return d
	case !bytes.Equal(want.stderr, got.stderr):
		return "stderr: " + firstDiff(first, second, want.stderr, got.stderr)
	case !bytes.Equal(want.stdout, got.stdout):
		return "stdout: " + firstDiff(first, second, want.stdout, got.stdout)
	}
	return ""
}

func fileDifference(first, second string, want, got []byte) string {
	switch {
	case want == nil && got == nil:
		return ""
	case want == nil:
		return "written by " + second + " only"
	case got == nil:
		return "written by " + first + " only"
	case !bytes.Equal(want, got):
		return firstDiff(first, second, want, got)
	}
	return ""
}

// firstDiff shows the first line that differs.
func firstDiff(first, second string, want, got []byte) string {
	w, g := bytes.Split(want, []byte("\n")), bytes.Split(got, []byte("\n"))
	for i := 0; i < len(w) || i < len(g); i++ {
		var a, b []byte
		if i < len(w) {
			a = w[i]
		}
		if i < len(g) {
			b = g[i]
		}
		if !bytes.Equal(a, b) || i >= len(w) || i >= len(g) {
			return fmt.Sprintf("line %d: %s %q, %s %q (%d and %d bytes)", i+1, first, clip(string(a)), second, clip(string(b)), len(want), len(got))
		}
	}
	return ""
}

// ── processes and results ────────────────────────────────────────────────

const maxOutput = 16 << 20

type outcome struct {
	stdout, stderr []byte
	exit           int
	signal         syscall.Signal
	timeout        bool
	startErr       error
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

type capped struct{ bytes.Buffer }

func (c *capped) Write(p []byte) (int, error) {
	if room := maxOutput - c.Len(); room > 0 {
		c.Buffer.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

// execute runs a program in dir, in a process group of its own, with the file
// stdin, if any, as its standard input.
func execute(dir string, limit time.Duration, stdin, name string, args ...string) (o outcome) {
	// Here too, for the tests of this command: a crash that waits for a core
	// dump can outlive its limit.
	if err := rundir.NoCoreDumps(); err != nil {
		return outcome{startErr: err}
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	var input *os.File
	if stdin != "" {
		f, err := os.Open(stdin)
		if err != nil {
			return outcome{startErr: fmt.Errorf("no input %s", filepath.Base(stdin))}
		}
		defer f.Close()
		input = f
	}
	var stdout, stderr capped
	_, err := rundir.Run(func() *exec.Cmd {
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Dir = dir
		// The workloads must not depend on the caller's environment.
		cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + dir, "LANG=C", "LC_ALL=C", "TZ=UTC"}
		if input != nil {
			cmd.Stdin = input
		}
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
		cmd.WaitDelay = time.Second
		return cmd
	})
	if rundir.CannotStart(err) {
		fatalf("cannot start %s in %s: %v", name, dir, err)
	}
	o.stdout, o.stderr = stdout.Bytes(), stderr.Bytes()
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		o.timeout = true
	case errors.As(err, &exit):
		ws := exit.Sys().(syscall.WaitStatus)
		if ws.Signaled() {
			o.signal = ws.Signal()
		} else {
			o.exit = ws.ExitStatus()
		}
	case err != nil:
		o.startErr = err
	}
	return o
}

var (
	errorLine = regexp.MustCompile(`(?i)error|undefined|panic|fatal`)
	// The counts that end a compile say nothing by themselves.
	errorCount = regexp.MustCompile(`\d+ error\(s\)`)
)

// firstError picks the line that says what went wrong with a build.
func firstError(o outcome) string {
	text := string(o.stderr) + string(o.stdout)
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if errorCount.MatchString(l) && i > 0 {
			return clip(strings.Join(lines[max(0, i-2):i+1], " | "))
		}
		if errorLine.MatchString(l) && !strings.HasPrefix(l, "linker: pulled") {
			// The linker of a Mac says what is undefined on the next line.
			if macos && strings.HasSuffix(l, ":") && i+1 < len(lines) {
				l += " " + strings.TrimSpace(lines[i+1])
			}
			return clip(l)
		}
	}
	if o.signal != 0 || o.timeout {
		return o.describe()
	}
	return o.describe() + ": " + clip(lines[0])
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 220 {
		s = s[:220] + "..."
	}
	return s
}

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
// many programs got worse: passed before and do not now, or, when all ran, are
// gone.
func compare(tracked map[string]string, results []result, whole bool) int {
	worse := 0
	seen := map[string]bool{}
	for _, r := range results {
		seen[r.name] = true
		old, known := tracked[r.name]
		switch {
		case !known:
			fmt.Printf("new: %s %s\n", r.name, r.class)
		case old == r.class:
		case old == pass:
			worse++
			fmt.Printf("worse: %s: %s -> %s\n", r.name, old, r.class)
		case r.class == pass:
			fmt.Printf("better: %s: %s -> %s\n", r.name, old, r.class)
		default:
			fmt.Printf("changed: %s: %s -> %s\n", r.name, old, r.class)
		}
	}
	for name := range tracked {
		if whole && !seen[name] {
			worse++
			fmt.Printf("worse: %s: not run\n", name)
		}
	}
	fmt.Printf("against %s: %d worse\n", baseline, worse)
	return worse
}

func mustRun(dir, name string, args ...string) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
}

func check(err error) {
	if err != nil {
		fatalf("%v", err)
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "progtest: "+format+"\n", args...)
	os.Exit(2)
}
