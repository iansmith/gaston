// Command libctest builds libc-test with gaston against the gaston-built musl,
// runs every test natively and reports against the gcc reference.
//
// Run it from the repository root, after third-party/musl/fetch.sh and
// third-party/musl/reference.sh:
//
//	go run ./cmd/libctest                        # pure: gaston compiles and links
//	go run ./cmd/libctest -mode hybrid           # both cross-checks, GNU ld links
//	go run ./cmd/libctest -mode gcc-tests        # gcc's tests on gaston's library
//	go run ./cmd/libctest -mode gcc-libc         # gaston's tests on gcc's library
//	go run ./cmd/libctest -mode hybrid -ld gaston    # the same, gaston links
//	go run ./cmd/libctest -mode dynamic          # dynamic programs, gaston's libc.so
//	go run ./cmd/libctest -mode dynamic-hybrid   # its cross-checks with gcc and GNU ld
//	go run ./cmd/libctest -check                 # one gcc object never breaks a test
//	go run ./cmd/libctest -bisect functional/x   # which gaston objects break x
//
// It rebuilds gaston and libmusl.a first (-no-build keeps them). Every run
// works in a directory of its own, build/libctest/<what>/run.*, and publishes
// its result files to build/libctest/<what>/. The exit status is 0 only when
// every target test passes (with -check, when no replacement
// breaks a test); 2 means the harness itself could not run.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"gaston/internal/muslsrc"
	"gaston/internal/rundir"
)

type options struct {
	root, mode, ld, bisect, checkTests string
	jobs                               int
	timeout                            time.Duration
	noBuild, update, check, noPIE      bool
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "__cc" {
		exitTool(runCC(os.Args[2:], os.Stdout, os.Stderr))
	}
	if len(os.Args) > 1 && os.Args[1] == "__ar" {
		exitTool(runAR(os.Args[2:]))
	}
	var o options
	flag.StringVar(&o.root, "root", ".", "repository `directory`")
	flag.StringVar(&o.mode, "mode", modePure, "pure, gcc-tests, gcc-libc, or hybrid for the last two; "+
		"dynamic, dynamic-gcc-tests, dynamic-gcc-libc, or dynamic-hybrid for the last two; dynamic-reference")
	flag.BoolVar(&o.noPIE, "no-pie", false, "link the programs of the dynamic modes at a fixed address")
	flag.StringVar(&o.ld, "ld", "gnu", "the `linker` of the hybrid modes: gnu or gaston")
	flag.StringVar(&o.bisect, "bisect", "", "find the gaston objects of the library and of this `test` that break it")
	flag.IntVar(&o.jobs, "j", 0, "parallel builds and tests (default: the CPU count, a quarter of it on a loaded host)")
	flag.DurationVar(&o.timeout, "timeout", 30*time.Second, "time limit for one test")
	flag.BoolVar(&o.noBuild, "no-build", false, "use build/gaston and build/libmusl.a as they are")
	flag.BoolVar(&o.check, "check", false, "replace one gaston object at a time by gcc's in passing tests")
	flag.StringVar(&o.checkTests, "check-tests", strings.Join(checkDefault, " "), "the `tests` of -check")
	flag.BoolVar(&o.update, "update-baseline", false, "rewrite the tracked baseline in third-party/musl/gaston/")
	flag.Parse()
	if o.bisect != "" {
		o.mode = "hybrid"
	}
	ok, err := run(o, os.Stdout)
	switch {
	case err != nil:
		fmt.Fprintf(os.Stderr, "libctest: %v\n", err)
		os.Exit(2)
	case !ok:
		os.Exit(1)
	}
}

func exitTool(err error) {
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		os.Exit(1) // the tool has said why
	case err != nil:
		fmt.Fprintf(os.Stderr, "libctest cc: %v\n", err)
		os.Exit(1)
	}
	os.Exit(0)
}

// defaultJobs is the CPU count, less on a host that is already busy.
func defaultJobs(loadavg string, cpus int) int {
	if f := strings.Fields(loadavg); len(f) > 0 {
		if load, err := strconv.ParseFloat(f[0], 64); err == nil && load > 12 {
			return max(cpus/4, 1)
		}
	}
	return cpus
}

// session is the state one invocation builds up.
// workspace is one run of the harness: its directory and what was built in it.
type workspace struct {
	o        options
	root     string
	base     string // build/libctest/<what>
	dir      string // base/run.*, held until the process ends
	musl     string // muslbuild's outputs for this run
	gaston   string
	held     *os.File
	compiled string // how much of musl compiled
}

// publishedOutputs are muslbuild's, kept in build/ for other tools.
func publishedOutputs(musl string) ([]string, error) {
	crt, err := filepath.Glob(filepath.Join(musl, "*crt*.o"))
	if err != nil {
		return nil, err
	}
	names := []string{"musl-obj", "libmusl.a", "musl-report.txt"}
	if exists(filepath.Join(musl, "libmusl.so")) {
		names = append(names, "libmusl.so")
	}
	for _, f := range crt {
		names = append(names, filepath.Base(f))
	}
	return names, nil
}

// copyEntry copies from/name, a file or a directory, into the directory to.
func copyEntry(from, to, name string) error {
	if out, err := exec.Command("cp", "-a", filepath.Join(from, name), filepath.Join(to, name)).CombinedOutput(); err != nil {
		return fmt.Errorf("cp %s: %v: %s", name, err, out)
	}
	return nil
}

// publishBuild copies what this run built to build/.
func (w *workspace) publishBuild() error {
	build := filepath.Join(w.root, "build")
	names, err := publishedOutputs(w.musl)
	if err != nil {
		return err
	}
	stage, err := os.MkdirTemp(build, "libctest.run.")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := copyEntry(filepath.Dir(w.gaston), stage, "gaston"); err != nil {
		return err
	}
	for _, name := range names {
		if err := copyEntry(w.musl, stage, name); err != nil {
			return err
		}
	}
	return rundir.Exclusive(build, func() error {
		for _, name := range append(names, "gaston") {
			if err := rundir.PublishEntry(stage, build, name); err != nil {
				return err
			}
		}
		return nil
	})
}

// reuseBuild copies build/ into the run's directory, for -no-build.
func (w *workspace) reuseBuild() error {
	build := filepath.Join(w.root, "build")
	return rundir.Exclusive(build, func() error {
		names, err := publishedOutputs(build)
		if err != nil {
			return err
		}
		if err := copyEntry(build, filepath.Dir(w.gaston), "gaston"); err != nil {
			return err
		}
		for _, name := range names {
			if err := copyEntry(build, w.musl, name); err != nil {
				return err
			}
		}
		return nil
	})
}

func newWorkspace(o options, what string) (*workspace, error) {
	root, err := filepath.Abs(o.root)
	if err != nil {
		return nil, err
	}
	for _, need := range []struct{ path, script string }{
		{"musl", "fetch.sh"}, {"libc-test", "fetch.sh"}, {"build/musl-ref/tests/common", "reference.sh"},
	} {
		if !exists(filepath.Join(root, need.path)) {
			return nil, fmt.Errorf("%s is missing: run third-party/musl/%s", need.path, need.script)
		}
	}
	w := &workspace{o: o, root: root, base: filepath.Join(root, "build", "libctest", what)}
	if err := os.MkdirAll(w.base, 0o755); err != nil {
		return nil, err
	}
	if w.dir, w.held, err = rundir.New(w.base, false); err != nil {
		return nil, err
	}
	w.musl = filepath.Join(w.dir, "musl")
	w.gaston = filepath.Join(w.dir, "bin", "gaston")
	for _, d := range []string{w.musl, filepath.Dir(w.gaston)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	if o.noBuild {
		return w, w.reuseBuild()
	}
	for _, args := range [][]string{
		{"build", "-o", w.gaston, "."},
		{"run", "./cmd/muslbuild", "-gaston", w.gaston, "-out", w.musl, "-j", strconv.Itoa(o.jobs)},
	} {
		cmd := exec.Command("go", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("go %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	return w, w.publishBuild()
}

// session is one mode's build of libc-test in a workspace.
type session struct {
	*workspace
	mode string
	l    layout
	tree *muslTree
	m    *maker
	hy   *hybrid // nil in pure mode, unless a hybrid link is wanted
}

// newSession prepares to build libc-test as mode says. With units, the hybrid
// units are wanted even though the build is a pure one.
func (w *workspace) newSession(mode, sub string, units bool) (*session, error) {
	s := &session{workspace: w, mode: mode, l: newLayout(w.root, filepath.Join(w.dir, sub))}
	s.l.musl, s.l.dynamic = w.musl, isDynamic(mode)
	err := s.l.prepare()
	if err != nil {
		return nil, err
	}
	if s.tree, err = loadMuslTree(s.l); err != nil {
		return nil, err
	}
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cc := ccConfig{
		Gaston:   w.gaston,
		GastonLD: w.o.ld == "gaston",
		Timeout:  time.Minute,
		CRT1:     filepath.Join(w.musl, "crt1.o"),
		Libmusl:  filepath.Join(w.musl, "libmusl.a"),
		Flags: muslsrc.UserFlags(filepath.Join(w.root, "musl"),
			filepath.Join(w.root, "third-party", "musl", "overlay")),
	}
	if units || mode == modeGCCTests || mode == modeGCCLibc {
		if s.hy, err = newHybrid(s.l, s.tree); err != nil {
			return nil, err
		}
	}
	switch mode {
	case modeGCCTests:
		cc.ReferenceCC = filepath.Join(s.l.ref, "sysroot", "bin", "musl-gcc")
		if !exists(cc.ReferenceCC) {
			return nil, fmt.Errorf("%s is missing: run third-party/musl/reference.sh", cc.ReferenceCC)
		}
		cc.GNU = s.hy.gastonLibc()
	case modeGCCLibc:
		if cc.GNU, err = referenceLibc(s.l); err != nil {
			return nil, err
		}
	}
	if isDynamic(mode) {
		if err := s.dynamicCC(&cc); err != nil {
			return nil, err
		}
	}
	s.m = &maker{l: s.l, self: self, cc: cc, jobs: w.o.jobs}
	return s, nil
}

func run(o options, stdout io.Writer) (bool, error) {
	if o.jobs <= 0 {
		load, _ := os.ReadFile("/proc/loadavg")
		o.jobs = defaultJobs(string(load), runtime.NumCPU())
	}
	var modes []string
	switch o.mode {
	case modePure, modeGCCTests, modeGCCLibc:
		modes = []string{o.mode}
	case modeDynamic, modeDynamicGCCTests, modeDynamicGCCLibc, modeDynamicRef:
		modes = []string{o.mode}
	case "dynamic-hybrid":
		modes = []string{modeDynamicGCCTests, modeDynamicGCCLibc}
	case "hybrid":
		modes = []string{modeGCCTests, modeGCCLibc}
	default:
		return false, fmt.Errorf("unknown mode %q", o.mode)
	}
	switch {
	case o.ld != "gnu" && o.ld != "gaston":
		return false, fmt.Errorf("unknown linker %q", o.ld)
	case o.ld == "gaston" && (o.mode == modePure || o.bisect != "" || o.check || o.update):
		return false, errors.New("-ld gaston is for a run of the hybrid modes, whose baselines are GNU ld's")
	}
	switch {
	case isDynamic(o.mode) && (o.ld != "gnu" || o.check):
		return false, errors.New("-ld and -check are for the static modes")
	case o.noPIE && !isDynamic(o.mode):
		return false, errors.New("-no-pie is for the dynamic modes")
	case o.update && isDynamic(o.mode) && (o.mode != modeDynamicRef || o.noPIE):
		return false, errors.New("of the dynamic modes only dynamic-reference has a tracked result file")
	}
	what := o.mode
	switch {
	case o.bisect != "":
		what = "bisect"
	case o.check:
		what = "check"
	}
	w, err := newWorkspace(o, what)
	if err != nil {
		return false, err
	}
	defer w.held.Close()
	ok := true
	if o.bisect != "" || o.check {
		// Both start from gaston's tests linked with gaston's library.
		s, err := w.newSession(modePure, "pure", true)
		if err != nil {
			return false, err
		}
		tests, err := s.m.tests()
		if err != nil {
			return false, err
		}
		if o.bisect != "" {
			ok, err = s.bisect(stdout, tests, o.bisect)
		} else {
			ok, err = s.check(stdout, tests, strings.Fields(o.checkTests))
		}
		if err != nil {
			return false, err
		}
	} else {
		for _, mode := range modes {
			s, err := w.newSession(mode, mode, false)
			if err != nil {
				return false, err
			}
			if isDynamic(mode) {
				matched, err := s.fullDynamic(stdout)
				if err != nil {
					return false, err
				}
				ok = ok && matched
				continue
			}
			tests, err := s.m.tests()
			if err != nil {
				return false, err
			}
			matched, err := s.full(stdout, tests)
			if err != nil {
				return false, err
			}
			ok = ok && matched
		}
	}
	return ok, rundir.Publish(w.base, w.dir)
}

// referenceRunner is for hybrid links: the runner should not be under test
// while compiler bugs are being isolated.
func (s *session) referenceRunner() *runner {
	return &runner{timeout: s.o.timeout, scratch: filepath.Join(s.l.work, "run"),
		runtest: filepath.Join(s.l.ref, "tests", "common", "runtest-static.exe")}
}

// runner chooses how programs are run, and says which way in words.
func (s *session) runner() (*runner, string, error) {
	if s.mode != modePure && s.mode != modeDynamic {
		return s.referenceRunner(), "the reference's gcc-built runtest", nil
	}
	r := &runner{timeout: s.o.timeout, scratch: filepath.Join(s.l.work, "run")}
	direct := fmt.Sprintf("direct, %s timeout and %d KiB stack limit (gaston-built runtest: ", s.o.timeout, stackKiB)
	runtest := s.l.exe("common/runtest")
	if err := s.m.make(runtest); err != nil {
		return nil, "", err
	}
	if !exists(runtest) {
		why := "does not link"
		if !exists(s.l.object("common/runtest")) {
			why = "does not compile"
		}
		return r, direct + why + ")", nil
	}
	// It is only trusted if it tells a passing program from a failing one.
	dir := filepath.Join(s.l.work, "probe")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, "", err
	}
	through := &runner{runtest: runtest, timeout: s.o.timeout, scratch: r.scratch}
	for _, probe := range []struct {
		name, src string
		want      Status
	}{{"pass", "int main(void) { return 0; }\n", Pass}, {"fail", "int main(void) { return 3; }\n", Fail}} {
		src, obj, exe := filepath.Join(dir, probe.name+".c"), filepath.Join(dir, probe.name+".o"), filepath.Join(dir, probe.name)
		if err := os.WriteFile(src, []byte(probe.src), 0o644); err != nil {
			return nil, "", err
		}
		for _, args := range [][]string{{"-c", "-o", obj, src}, {"-o", exe, obj}} {
			cmd := exec.Command(s.m.self, append([]string{"__cc"}, args...)...)
			env, err := s.m.environ()
			if err != nil {
				return nil, "", err
			}
			cmd.Env = env
			if out, err := cmd.CombinedOutput(); err != nil {
				return r, direct + "no probe program: " + s.l.trimPaths(firstError(out)) + ")", nil
			}
		}
		got, err := through.run(exe, filepath.Join(dir, probe.name+".log"))
		if err != nil {
			return nil, "", err
		}
		if got.status != probe.want {
			return r, direct + fmt.Sprintf("reports %s for a program that should %s)", got.status, probe.name), nil
		}
	}
	return through, "the gaston-built runtest", nil
}

func (s *session) full(stdout io.Writer, tests []test) (bool, error) {
	if err := s.m.build(tests); err != nil {
		return false, err
	}
	r, how, err := s.runner()
	if err != nil {
		return false, err
	}
	results, err := s.evaluate(r, tests)
	if err != nil {
		return false, err
	}

	reference, err := readResults(filepath.Join(s.l.root, "third-party", "musl", "reference", "libc-test-static.txt"))
	if err != nil {
		return false, err
	}
	f, err := os.Open(filepath.Join(s.l.root, "third-party", "musl", "libc-test-deferred.txt"))
	if err != nil {
		return false, err
	}
	defer f.Close()
	deferred, err := parseDeferred(f, reference)
	if err != nil {
		return false, fmt.Errorf("libc-test-deferred.txt: %w", err)
	}

	statuses := map[string]Status{}
	for _, t := range results {
		statuses[t.name] = t.status
	}
	for name := range reference {
		if _, ok := statuses[name]; !ok {
			return false, fmt.Errorf("%s is in the reference but was not run", name)
		}
	}
	entries := s.tree.report
	ok, failed := 0, 0
	for _, e := range entries {
		switch e.status {
		case "ok":
			ok++
		case "failed":
			failed++
		}
	}
	if err := s.findVacuous(results); err != nil {
		return false, err
	}
	rep := &report{
		mode: s.mode, runner: how, results: results, target: targetSet(reference, deferred),
		musl:       fmt.Sprintf("%d of %d files compile", ok, ok+failed),
		measuredOn: measuredOn(s.l.root),
		why:        s.tree.whyMissing,
	}
	if s.mode == modeGCCTests {
		dir := filepath.Join(s.l.work, "whole")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return false, err
		}
		if rep.ldDiagnostics, err = s.hy.wholeLink(dir, s.l.object("api/main")); err != nil {
			return false, err
		}
	}

	var full, console bytes.Buffer
	matched := rep.summary(&full)
	rep.causes(&full, 0)
	rep.hybridNotes(&full, 0)
	rep.summary(&console)
	rep.causes(&console, 10)
	rep.hybridNotes(&console, 10)

	resultText := formatResults(statuses)
	suffix := ""
	if s.mode != modePure {
		suffix = "-" + s.mode
	}
	published := filepath.Join(s.root, "build", "libctest", s.mode)
	if err := os.MkdirAll(published, 0o755); err != nil {
		return false, err
	}
	resultFile, causesFile := filepath.Join(published, "libc-test-static.txt"), filepath.Join(published, "causes.txt")
	for path, data := range map[string][]byte{resultFile: resultText, causesFile: full.Bytes()} {
		if err := rundir.ReplaceFile(path, data); err != nil {
			return false, err
		}
	}
	stdout.Write(console.Bytes())
	fmt.Fprintf(stdout, "\nresults: %s\ncauses:  %s\nlogs:    %s (test output), %s/*/*.err (diagnostics)\n",
		resultFile, causesFile, s.l.logs, s.l.b)

	name := "libc-test-static.txt"
	if s.mode != modePure {
		name = "libc-test" + suffix + ".txt"
	}
	tracked := filepath.Join(s.root, "third-party", "musl", "gaston")
	baseline := filepath.Join(tracked, name)
	if old, err := readResults(baseline); err == nil {
		fmt.Fprintln(stdout)
		diffResults(old, statuses).write(stdout)
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if s.o.update {
		if err := os.MkdirAll(tracked, 0o755); err != nil {
			return false, err
		}
		if err := rundir.ReplaceFile(baseline, resultText); err != nil {
			return false, err
		}
		if err := rundir.ReplaceFile(filepath.Join(tracked, "causes"+suffix+".txt"), full.Bytes()); err != nil {
			return false, err
		}
	}
	return matched == len(rep.target), nil
}

// findVacuous marks the tests that check nothing.
func (s *session) findVacuous(results []testResult) error {
	for i := range results {
		src, err := os.ReadFile(filepath.Join(s.l.src, "src", results[i].name+".c"))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		results[i].vacuous = !results[i].compileOnly && emptyUnderBinary128(src)
	}
	return nil
}

// measuredOn names the commit of master that the working tree builds on.
func measuredOn(root string) string {
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", root}, args...)...).Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	for _, master := range []string{"origin/master", "master"} {
		if base := git("merge-base", "HEAD", master); base != "" {
			return "master " + base
		}
	}
	return "commit " + git("rev-parse", "HEAD")
}

func readResults(path string) (map[string]Status, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parseResults(f)
}

// evaluate finds the status of every built test, running those that linked.
func (s *session) evaluate(r *runner, tests []test) ([]testResult, error) {
	helpers, err := s.l.helpers()
	if err != nil {
		return nil, err
	}
	// The symbols of helpers that did not compile, from the reference's.
	broken := map[string]string{}
	for _, h := range helpers {
		ref := filepath.Join(s.l.ref, "tests", h+".o")
		if h != "common/runtest" && !exists(s.l.object(h)) && exists(ref) {
			broken[h] = ref
		}
	}
	helperSymbols, err := definitions(broken)
	if err != nil {
		return nil, err
	}
	results := make([]testResult, len(tests))
	errs := make([]error, len(tests))
	next := make(chan int)
	var wg sync.WaitGroup
	for range s.o.jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				results[i], errs[i] = s.one(r, tests[i], helperSymbols)
			}
		}()
	}
	for i := range tests {
		next <- i
	}
	close(next)
	wg.Wait()
	slices.SortFunc(results, func(a, b testResult) int { return strings.Compare(a.name, b.name) })
	return results, errors.Join(errs...)
}

func (s *session) one(r *runner, t test, helperSymbols map[string]string) (testResult, error) {
	res := testResult{test: t}
	addBroken := func(obj string) {
		res.broken = append(res.broken, brokenObject{source: "src/" + obj + ".c", message: s.l.buildError(obj)})
	}
	if t.compileOnly {
		if res.status = Pass; !exists(s.l.object(t.name)) {
			res.status = BuildFail
			addBroken(t.name)
		}
		return res, nil
	}
	exe := s.l.exe(t.name)
	if exists(exe) {
		log := filepath.Join(s.l.logs, t.name+".log")
		o, err := r.run(exe, log)
		if err != nil {
			return res, err
		}
		res.status, res.signal = o.status, o.signal
		if o.status != Pass {
			// runtest's own verdict is already the status.
			for _, line := range headLines(log, 9) {
				if !runtestVerdict.MatchString(line) {
					res.output = append(res.output, s.l.trimPaths(line))
				}
			}
		}
		return res, nil
	}

	inputs, err := s.l.linkInputs(t.name)
	if err != nil {
		return res, err
	}
	// Every object the program needs that was not built.
	seen := map[string]bool{}
	for _, obj := range append([]string{s.l.object(t.name)}, inputs...) {
		if strings.HasSuffix(obj, ".o") && !exists(obj) && !seen[s.l.name(obj)] {
			seen[s.l.name(obj)] = true
			addBroken(s.l.name(obj))
		}
	}
	diag, _ := os.ReadFile(exe + ".ld.err")
	res.undefined = nil
	for _, sym := range undefinedSymbols(diag) {
		if h, ok := helperSymbols[sym]; ok {
			if !seen[h] {
				seen[h] = true
				addBroken(h)
			}
		} else {
			res.undefined = append(res.undefined, sym)
		}
	}
	res.status = LinkFail
	if len(res.broken) > 0 {
		res.status = BuildFail
	} else if len(res.undefined) == 0 {
		res.linkError = s.l.trimPaths(firstError(diag))
	}
	return res, nil
}

// bisect finds the gaston objects whose replacement by gcc's makes a test pass.
func (s *session) bisect(stdout io.Writer, tests []test, name string) (bool, error) {
	i := slices.IndexFunc(tests, func(t test) bool { return t.name == name })
	if i < 0 {
		return false, fmt.Errorf("no test %q", name)
	}
	t := tests[i]
	if t.compileOnly {
		return false, fmt.Errorf("%s is a compile-only check: there is nothing to run", name)
	}
	if err := s.m.build([]test{t}); err != nil {
		return false, err
	}
	inputs, err := s.l.linkInputs(name)
	if err != nil {
		return false, err
	}
	if inputs == nil {
		return false, fmt.Errorf("no link of %s was attempted, see %s", name, filepath.Join(s.l.logs, "make.log"))
	}
	b, err := s.newBisection(s.referenceRunner(), inputs, "steps")
	if err != nil {
		return false, err
	}
	fmt.Fprintf(stdout, "%s: %d gaston objects can be replaced\n", name, len(b.units))
	for _, u := range b.fixed {
		fmt.Fprintf(stdout, "  always from gcc: %s (gaston does not compile it)\n", u)
	}
	culprits, err := minimalFix(b.units, b.passes)
	fmt.Fprintf(stdout, "%d links and runs\n", b.runs)
	switch {
	case errors.Is(err, errPasses):
		fmt.Fprintf(stdout, "%s passes with every available gaston object\n", name)
		return true, nil
	case errors.Is(err, errNotFixed):
		fmt.Fprintf(stdout, "%s fails even with every object taken from gcc: the cause is outside what can be replaced "+
			"(GNU ld with gaston objects that have no gcc counterpart, or the runner); see %s\n",
			name, filepath.Join(b.dir, "run.log"))
		return false, nil
	case err != nil:
		return false, err
	}
	fmt.Fprintf(stdout, "replacing these %d with gcc's object makes it pass:\n", len(culprits))
	for _, c := range culprits {
		fmt.Fprintf(stdout, "  %s\n", s.hy.describe(c))
	}
	return false, nil
}
