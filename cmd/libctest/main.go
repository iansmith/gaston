// Command libctest builds libc-test with gaston against the gaston-built musl,
// runs every test natively and reports against the gcc reference.
//
// Run it from the repository root, after third-party/musl/fetch.sh and
// third-party/musl/reference.sh:
//
//	go run ./cmd/libctest                        # pure: gaston compiles and links
//	go run ./cmd/libctest -mode hybrid           # gaps filled from gcc, GNU ld links
//	go run ./cmd/libctest -bisect functional/x   # which gaston objects break x
//
// It rebuilds gaston and libmusl.a first (-no-build keeps them). Everything it
// writes is under build/libctest/pure/, hybrid/ or bisect/. The exit status is 0 only when every
// target test passes; 2 means the harness itself could not run.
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
)

type options struct {
	root, mode, bisect string
	jobs               int
	timeout            time.Duration
	noBuild, update    bool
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
	flag.StringVar(&o.mode, "mode", "pure", "pure or hybrid")
	flag.StringVar(&o.bisect, "bisect", "", "find the gaston objects that break this `test` in hybrid mode")
	flag.IntVar(&o.jobs, "j", 0, "parallel builds and tests (default: the CPU count, a quarter of it on a loaded host)")
	flag.DurationVar(&o.timeout, "timeout", 30*time.Second, "time limit for one test")
	flag.BoolVar(&o.noBuild, "no-build", false, "use build/gaston and build/libmusl.a as they are")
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
type session struct {
	o    options
	l    layout
	tree *muslTree
	m    *maker
	hy   *hybrid // hybrid mode only
}

func newSession(o options) (*session, error) {
	root, err := filepath.Abs(o.root)
	if err != nil {
		return nil, err
	}
	if o.mode != "pure" && o.mode != "hybrid" {
		return nil, fmt.Errorf("unknown mode %q", o.mode)
	}
	if o.jobs <= 0 {
		load, _ := os.ReadFile("/proc/loadavg")
		o.jobs = defaultJobs(string(load), runtime.NumCPU())
	}
	// Bisection has its own directory, so that the results of the run it
	// explains stay.
	dir := o.mode
	if o.bisect != "" {
		dir = "bisect"
	}
	s := &session{o: o, l: newLayout(root, dir)}
	for _, need := range []struct{ path, script string }{
		{"musl", "fetch.sh"}, {"libc-test", "fetch.sh"}, {"build/musl-ref/tests/common", "reference.sh"},
	} {
		if !exists(filepath.Join(root, need.path)) {
			return nil, fmt.Errorf("%s is missing: run third-party/musl/%s", need.path, need.script)
		}
	}
	gaston := filepath.Join(root, "build", "gaston")
	if !o.noBuild {
		for _, args := range [][]string{
			{"build", "-o", gaston, "."},
			{"run", "./cmd/muslbuild", "-gaston", gaston, "-j", strconv.Itoa(o.jobs)},
		} {
			cmd := exec.Command("go", args...)
			cmd.Dir = root
			if out, err := cmd.CombinedOutput(); err != nil {
				return nil, fmt.Errorf("go %s: %v\n%s", strings.Join(args, " "), err, out)
			}
		}
	}
	if err := s.l.prepare(); err != nil {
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
		Gaston:  gaston,
		Timeout: time.Minute,
		CRT1:    filepath.Join(root, "build", "crt1.o"),
		Libmusl: filepath.Join(root, "build", "libmusl.a"),
		Flags: muslsrc.UserFlags(filepath.Join(root, "musl"),
			filepath.Join(root, "third-party", "musl", "overlay")),
	}
	if o.mode == "hybrid" {
		if s.hy, err = newHybrid(s.l, s.tree); err != nil {
			return nil, err
		}
		if cc.GNU, err = s.hy.link(filepath.Join(s.l.work, "shim"), nil); err != nil {
			return nil, err
		}
	}
	s.m = &maker{l: s.l, self: self, cc: cc, jobs: o.jobs}
	return s, nil
}

func run(o options, stdout io.Writer) (bool, error) {
	s, err := newSession(o)
	if err != nil {
		return false, err
	}
	tests, err := s.m.tests()
	if err != nil {
		return false, err
	}
	if o.bisect != "" {
		return s.bisect(stdout, tests, o.bisect)
	}
	return s.full(stdout, tests)
}

// runner chooses how programs are run, and says which way in words.
func (s *session) runner() (*runner, string, error) {
	r := &runner{timeout: s.o.timeout, scratch: filepath.Join(s.l.work, "run")}
	if s.o.mode == "hybrid" {
		// The runner should not be under test while compiler bugs are
		// being isolated.
		r.runtest = filepath.Join(s.l.ref, "tests", "common", "runtest-static.exe")
		return r, "the reference's gcc-built runtest", nil
	}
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
	rep := &report{
		mode: s.o.mode, runner: how, results: results, target: targetSet(reference, deferred),
		musl:       fmt.Sprintf("%d of %d files compile", ok, ok+failed),
		measuredOn: measuredOn(s.l.root),
		why:        s.tree.whyMissing,
	}
	if s.hy != nil {
		mainObj := s.l.object("api/main")
		if rep.ldDiagnostics, err = s.hy.wholeLink(filepath.Join(s.l.work, "shim"), mainObj); err != nil {
			return false, err
		}
		rep.ldMissing, rep.ldFromGCC = s.hy.ldMissing, s.hy.longDoubleFromGCC()
	}

	var full, console bytes.Buffer
	matched := rep.summary(&full)
	rep.causes(&full, 0)
	rep.hybridNotes(&full, 0)
	rep.summary(&console)
	rep.causes(&console, 10)
	rep.hybridNotes(&console, 10)

	resultText := formatResults(statuses)
	for name, data := range map[string][]byte{"libc-test-static.txt": resultText, "causes.txt": full.Bytes()} {
		if err := os.WriteFile(filepath.Join(s.l.work, name), data, 0o644); err != nil {
			return false, err
		}
	}
	stdout.Write(console.Bytes())
	fmt.Fprintf(stdout, "\nresults: %s\ncauses:  %s\nlogs:    %s (test output), %s/*/*.err (diagnostics)\n",
		filepath.Join(s.l.work, "libc-test-static.txt"), filepath.Join(s.l.work, "causes.txt"), s.l.logs, s.l.b)

	suffix := ""
	if s.o.mode == "hybrid" {
		suffix = "-hybrid"
	}
	tracked := filepath.Join(s.l.root, "third-party", "musl", "gaston")
	baseline := filepath.Join(tracked, "libc-test-static"+suffix+".txt")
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
		if err := os.WriteFile(baseline, resultText, 0o644); err != nil {
			return false, err
		}
		if err := os.WriteFile(filepath.Join(tracked, "causes"+suffix+".txt"), full.Bytes(), 0o644); err != nil {
			return false, err
		}
	}
	return matched == len(rep.target), nil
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
	var funcs []string
	if s.hy != nil {
		if funcs, err = longDoubleFuncs(filepath.Join(s.l.root, "musl", "include")); err != nil {
			return nil, err
		}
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
				if s.hy != nil && !tests[i].compileOnly {
					src, _ := os.ReadFile(filepath.Join(s.l.src, "src", tests[i].name+".c"))
					results[i].unreliable = usesLongDouble(src, s.l.object(tests[i].name), funcs)
				}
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
	r, _, err := s.runner()
	if err != nil {
		return false, err
	}
	b, err := s.newBisection(r, inputs)
	if err != nil {
		return false, err
	}
	fmt.Fprintf(stdout, "%s: %d gaston objects can be replaced\n", name, len(b.units))
	for _, u := range b.fixed {
		fmt.Fprintf(stdout, "  always from gcc: %s (gaston does not compile it)\n", u)
	}
	funcs, err := longDoubleFuncs(filepath.Join(s.l.root, "musl", "include"))
	if err != nil {
		return false, err
	}
	src, _ := os.ReadFile(filepath.Join(s.l.src, "src", name+".c"))
	if why := usesLongDouble(src, s.l.object(name), funcs); why != "" {
		fmt.Fprintf(stdout, "  warning: unreliable, long double (%s)\n", why)
	}
	culprits, err := minimalFix(b.units, b.passes)
	fmt.Fprintf(stdout, "%d links and runs\n", b.runs)
	switch {
	case errors.Is(err, errPasses):
		fmt.Fprintf(stdout, "%s passes in hybrid mode with every available gaston object\n", name)
		return true, nil
	case errors.Is(err, errNotFixed):
		fmt.Fprintf(stdout, "%s fails even with every object taken from gcc: the cause is outside what can be replaced "+
			"(GNU ld with gaston objects that have no gcc counterpart, the shims, or the runner); see %s\n",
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
