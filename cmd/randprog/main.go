// Command randprog compiles random programs of csmith with the reference
// compiler and with gaston against a musl that gaston built, runs both and
// compares. A seed names a program, so a difference can be made again.
//
// Run it from the repository root, after third-party/musl/fetch.sh and
// third-party/musl/reference.sh, on a host with csmith 2.3.0:
//
//	go run ./cmd/randprog -seeds 1-200          # exit 1 if a seed differs
//	go run ./cmd/randprog -seeds 57 -keep       # keep the files of a difference
//	go run ./cmd/randprog -framecheck           # with gaston's check of stack sharing
//	go run ./cmd/randprog -float=false -packed=false
//	go run ./cmd/randprog -profile bitfields    # see -help for the profiles
//
// On a Mac, -macos compares the target for macOS with the cc of the Mac, and
// both programs have the library of the system (macos.go).
//
// Each seed gets one class:
//
//	SAME          the same output and exit status
//	REF-TIMEOUT   the reference's program runs over 10 seconds; not compared
//	COMPILE-FAIL  gaston does not compile it
//	LINK-FAIL     gaston does not link it
//	EXIT          another exit status, a signal or no end within a minute
//	OUTPUT        another output
//	GEN-FAIL      csmith failed
//	REF-FAIL      the reference does not compile it
//
// Without csmith the command says so and exits with status 0.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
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
	same        = "SAME"
	refTimeout  = "REF-TIMEOUT"
	compileFail = "COMPILE-FAIL"
	linkFail    = "LINK-FAIL"
	exitDiffers = "EXIT"
	outDiffers  = "OUTPUT"
	genFail     = "GEN-FAIL"
	refFail     = "REF-FAIL"
)

var classes = []string{same, refTimeout, compileFail, linkFail, exitDiffers, outDiffers, genFail, refFail}

// config is what the two builds of a seed are made with.
type config struct {
	csmith, ref, gaston     string
	refFlags                []string // besides -O0 -w
	headers                 []string // of csmith, for both compilers
	gastonFlags             []string
	link                    []string // what gaston makes the program "gaston" of p.o with
	csmithFlags             []string
	framecheck              bool
	compile, refRun, ourRun time.Duration
}

type verdict struct {
	seed          int
	class, detail string
}

// passed reports whether a seed is no reason to fail.
func (v verdict) passed() bool { return v.class == same || v.class == refTimeout }

type ran struct {
	out     []byte // standard output and error
	exit    int
	signal  syscall.Signal
	timeout bool
	err     error // it did not start
}

func (r ran) failed() bool { return r.exit != 0 || r.signal != 0 || r.timeout || r.err != nil }

func (r ran) status() string {
	switch {
	case r.timeout:
		return "timeout"
	case r.err != nil:
		return r.err.Error()
	case r.signal != 0:
		return "signal " + r.signal.String()
	}
	return "status " + strconv.Itoa(r.exit)
}

// run runs a command in dir, in a process group of its own, which is killed at
// the limit.
func run(dir string, limit time.Duration, env []string, name string, args ...string) (r ran) {
	// Here too, for the tests of this command: a crash that waits for a core
	// dump can outlive its limit.
	if err := rundir.NoCoreDumps(); err != nil {
		return ran{err: err}
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	var out bytes.Buffer
	_, err := rundir.Run(func() *exec.Cmd {
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Dir = dir
		if env != nil {
			cmd.Env = append(os.Environ(), env...)
		}
		cmd.Stdout, cmd.Stderr = &out, &out
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
		cmd.WaitDelay = time.Second
		return cmd
	})
	if rundir.CannotStart(err) {
		fatalf("cannot start %s in %s: %v", name, dir, err)
	}
	r.out = out.Bytes()
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		r.timeout = true
	case errors.As(err, &exit):
		if ws := exit.Sys().(syscall.WaitStatus); ws.Signaled() {
			r.signal = ws.Signal()
		} else {
			r.exit = ws.ExitStatus()
		}
	case err != nil:
		r.err = err
	}
	return r
}

// message is the first line of a compiler's output that is not a warning.
func message(r ran) string {
	for _, line := range strings.Split(string(r.out), "\n") {
		if line != "" && !strings.Contains(line, "warning") {
			return clip(line)
		}
	}
	return r.status()
}

func clip(s string) string {
	s = strings.ReplaceAll(strings.TrimSpace(s), "\n", " ")
	if len(s) > 160 {
		s = s[:160] + "..."
	}
	return s
}

// check builds the program of one seed with both compilers in dir and runs
// both.
func (cfg *config) check(dir string, seed int) verdict {
	v := func(class, detail string) verdict { return verdict{seed, class, detail} }
	gen := append([]string{"--seed", strconv.Itoa(seed)}, cfg.csmithFlags...)
	if r := run(dir, cfg.compile, nil, cfg.csmith, append(gen, "-o", "p.c")...); r.failed() {
		return v(genFail, message(r))
	}
	if r := run(dir, cfg.compile, nil, cfg.ref, slices.Concat(cfg.refFlags, []string{"-O0", "-w"}, cfg.headers, []string{"-o", "ref", "p.c"})...); r.failed() {
		return v(refFail, message(r))
	}
	want := run(dir, cfg.refRun, nil, filepath.Join(dir, "ref"))
	if want.timeout {
		return v(refTimeout, "")
	}
	var env []string
	if cfg.framecheck {
		env = []string{"GASTON_FRAMECHECK=1"}
	}
	args := slices.Concat(cfg.gastonFlags, []string{"-w"}, cfg.headers)
	if r := run(dir, cfg.compile, env, cfg.gaston, append(args, "-c", "-o", "p.o", "p.c")...); r.failed() {
		return v(compileFail, message(r))
	}
	if r := run(dir, cfg.compile, nil, cfg.gaston, cfg.link...); r.failed() {
		return v(linkFail, message(r))
	}
	got := run(dir, cfg.ourRun, nil, filepath.Join(dir, "gaston"))
	switch {
	case got.status() != want.status():
		return v(exitDiffers, fmt.Sprintf("gaston: %s, reference: %s", got.status(), want.status()))
	case !bytes.Equal(got.out, want.out):
		return v(outDiffers, fmt.Sprintf("gaston: %q, reference: %q", clip(string(got.out)), clip(string(want.out))))
	}
	return v(same, "")
}

// seeds is the verdict on each of them, in their order: every seed in its own
// directory below dir, which is removed again unless keep holds it for a
// difference.
func (cfg *config) seeds(out io.Writer, dir string, first, last, jobs int, keep bool) (verdicts []verdict, err error) {
	verdicts = make([]verdict, last-first+1)
	var mu sync.Mutex
	var wg sync.WaitGroup
	work := make(chan int)
	for range max(jobs, 1) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for seed := range work {
				d := filepath.Join(dir, "seed-"+strconv.Itoa(seed))
				var v verdict
				e := os.MkdirAll(d, 0o755)
				if e == nil {
					v = cfg.check(d, seed)
					if v.passed() || !keep {
						e = os.RemoveAll(d)
					}
				}
				mu.Lock()
				verdicts[seed-first] = v
				if e != nil {
					err = e
				} else if v.class != same {
					fmt.Fprintln(out, strings.TrimSpace(fmt.Sprintf("%d %s %s", v.seed, v.class, v.detail)))
				}
				mu.Unlock()
			}
		}()
	}
	for i := range verdicts {
		work <- first + i
	}
	close(work)
	wg.Wait()
	return verdicts, err
}

// count is how many seeds have each class, and how many of them failed.
func count(verdicts []verdict) (counts map[string]int, failed int) {
	counts = map[string]int{}
	for _, v := range verdicts {
		counts[v.class]++
		if !v.passed() {
			failed++
		}
	}
	return counts, failed
}

// results is the file of -o: a line for each seed with its class.
func results(verdicts []verdict) []byte {
	var b bytes.Buffer
	for _, v := range verdicts {
		fmt.Fprintf(&b, "%d %s\n", v.seed, v.class)
	}
	return b.Bytes()
}

// worse prints the seeds that fail and did not in the results of an earlier
// run, the file of -diff, and returns how many they are. A seed that the file
// does not have counts as one that passed.
func worse(out io.Writer, tracked []byte, verdicts []verdict) int {
	before := map[string]verdict{}
	for _, line := range strings.Split(string(tracked), "\n") {
		if fields := strings.Fields(line); len(fields) == 2 && slices.Contains(classes, fields[1]) {
			before[fields[0]] = verdict{class: fields[1]}
		}
	}
	n := 0
	for _, v := range verdicts {
		old, known := before[strconv.Itoa(v.seed)]
		if !known {
			old.class = same
		}
		if !v.passed() && old.passed() {
			n++
			fmt.Fprintf(out, "worse: %d: %s -> %s\n", v.seed, old.class, v.class)
		}
	}
	return n
}

func parseSeeds(s string) (first, last int, err error) {
	a, b, ranged := strings.Cut(s, "-")
	if !ranged {
		b = a
	}
	if first, err = strconv.Atoi(a); err == nil {
		last, err = strconv.Atoi(b)
	}
	if err != nil || first < 0 || last < first || last-first == math.MaxInt {
		return 0, 0, fmt.Errorf("-seeds %q: want N or A-B", s)
	}
	return first, last, nil
}

func summary(counts map[string]int) string {
	var parts []string
	total := 0
	for _, c := range classes {
		if n := counts[c]; n > 0 {
			total += n
			parts = append(parts, fmt.Sprintf("%d %s", n, c))
		}
	}
	return fmt.Sprintf("%d seeds: %s", total, strings.Join(parts, ", "))
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "randprog: "+format+"\n", args...)
	os.Exit(2)
}

func mustRun(dir, name string, args ...string) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
}

func main() {
	if err := rundir.NoCoreDumps(); err != nil {
		fatalf("%v", err)
	}
	var (
		seeds      = flag.String("seeds", "1-40", "the `range` of csmith seeds, A-B or one")
		jobs       = flag.Int("j", 2, "programs checked at a time")
		float      = flag.Bool("float", true, "generate floating point")
		packed     = flag.Bool("packed", true, "generate packed structs")
		framecheck = flag.Bool("framecheck", false, "compile with GASTON_FRAMECHECK=1")
		keep       = flag.Bool("keep", false, "keep the files of every seed that fails, and print where")
		prof       = flag.String("profile", "default", "the `name` of what csmith is turned towards:"+profileHelp())
		ref        = flag.String("cc", "build/musl-ref/sysroot/bin/musl-gcc", "the reference compiler; with -macos, "+macCC)
		headers    = flag.String("headers", "/usr/include/csmith", "csmith's `directory` of headers")
		macos      = flag.Bool("macos", false, "on a Mac: compare the target for macOS, gaston "+macTarget+", with the cc of the Mac")
		out        = flag.String("o", "", "write a line for each seed with its class to this `file`")
		diff       = flag.String("diff", "", "compare with this `file` of an earlier -o; exit 1 only if a seed that passed there fails")
	)
	flag.Parse()
	if *macos && !flagSet("cc") {
		*ref = macCC
	}
	first, last, err := parseSeeds(*seeds)
	if err != nil {
		fatalf("%v", err)
	}
	if flag.NArg() > 0 {
		fatalf("unexpected argument %q", flag.Arg(0))
	}
	chosen, ok := profiles[*prof]
	if !ok {
		fatalf("no -profile %q; the profiles are:%s", *prof, profileHelp())
	}
	csmith, err := exec.LookPath("csmith")
	if err != nil {
		if *diff != "" {
			fatalf("-diff requires csmith 2.3.0: %v", err)
		}
		fmt.Println("randprog: skipped: csmith is not installed, so no program was checked")
		return
	}
	if host := map[bool]string{false: "linux", true: "darwin"}[*macos]; runtime.GOOS != host || runtime.GOARCH != "arm64" {
		fatalf("the programs run on %s/arm64 only", host)
	}

	root, err := os.Getwd()
	if err != nil {
		fatalf("%v", err)
	}
	refPath, err := filepath.Abs(*ref)
	if err == nil {
		_, err = os.Stat(refPath)
	}
	if err != nil {
		fatalf("no reference compiler (third-party/musl/reference.sh makes it): %v", err)
	}
	musl := filepath.Join(root, "musl")
	if _, err := os.Stat(filepath.Join(musl, "src")); err != nil && !*macos {
		fatalf("no musl sources (third-party/musl/fetch.sh): %v", err)
	}
	// Read before the run, which -o may point at the same file.
	var tracked []byte
	if *diff != "" {
		if tracked, err = os.ReadFile(*diff); err != nil {
			fatalf("%v", err)
		}
	}
	base := filepath.Join(root, "build", "randprog")
	if err := os.MkdirAll(base, 0o755); err != nil {
		fatalf("%v", err)
	}
	// A run has its own compiler and library, so that two runs, or a change to
	// the sources while one is going on, do not disturb each other.
	dir, err := os.MkdirTemp(base, "run-")
	if err != nil {
		fatalf("%v", err)
	}
	// csmith writes platform.info where it runs.
	look := exec.Command(csmith, "--version")
	look.Dir = dir
	version, err := look.Output()
	line, _, _ := strings.Cut(string(version), "\n")
	if err != nil || strings.TrimSpace(line) != "csmith 2.3.0" {
		if *diff != "" {
			fatalf("-diff requires csmith 2.3.0, got %q", line)
		}
		fmt.Printf("randprog: note: %q is not csmith 2.3.0, so a seed names another program than elsewhere\n", line)
	}
	lib := filepath.Join(dir, "musl")
	cfg := &config{
		csmith: csmith, ref: refPath, refFlags: []string{"-static"},
		gaston:      filepath.Join(dir, "gaston"),
		headers:     []string{"-I", *headers},
		gastonFlags: muslsrc.UserFlags(musl, filepath.Join(root, "third-party", "musl", "overlay")),
		link:        []string{"-musl", "-link", "-o", "gaston", filepath.Join(lib, "crt1.o"), "p.o", filepath.Join(lib, "libmusl.a")},
		framecheck:  *framecheck,
		compile:     5 * time.Minute, refRun: 10 * time.Second, ourRun: time.Minute,
	}
	if *macos {
		cfg.forMacOS()
	}
	cfg.csmithFlags = []string{"--no-float", "--no-packed-struct"}
	if *float {
		cfg.csmithFlags[0] = "--float"
	}
	if *packed {
		cfg.csmithFlags[1] = "--packed-struct"
	}
	cfg.csmithFlags = append(cfg.csmithFlags, chosen.args...)
	cfg.headers = append(cfg.headers, chosen.cflags...)
	if chosen.probs != "" {
		file := filepath.Join(dir, "probabilities.txt")
		if err := os.WriteFile(file, []byte(chosen.probs), 0o644); err != nil {
			fatalf("%v", err)
		}
		cfg.csmithFlags = append(cfg.csmithFlags, "--probability-configuration", file)
	}
	mustRun(root, "go", "build", "-o", cfg.gaston, ".")
	if !*macos {
		mustRun(root, "go", "run", "./cmd/muslbuild", "-gaston", cfg.gaston, "-out", lib, "-j", strconv.Itoa(max(*jobs, 1)))
	}

	start := time.Now()
	verdicts, err := cfg.seeds(os.Stdout, dir, first, last, *jobs, *keep)
	if err == nil && *out != "" {
		err = rundir.ReplaceFile(*out, results(verdicts))
	}
	if err != nil {
		fatalf("%v", err)
	}
	counts, failed := count(verdicts)
	fmt.Printf("%s (%s)\n", summary(counts), time.Since(start).Round(time.Second))
	if failed > 0 && *keep {
		fmt.Printf("kept: %s\n", dir)
	} else if err := os.RemoveAll(dir); err != nil {
		fatalf("%v", err)
	}
	if *diff != "" {
		failed = worse(os.Stdout, tracked, verdicts)
		fmt.Printf("against %s: %d worse\n", *diff, failed)
	}
	if failed > 0 {
		os.Exit(1)
	}
}

// flagSet reports whether the command line has the flag.
func flagSet(name string) (set bool) {
	flag.Visit(func(f *flag.Flag) { set = set || f.Name == name })
	return set
}
