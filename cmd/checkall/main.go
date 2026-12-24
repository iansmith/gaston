// Command checkall runs every check a merge needs and says in one line each
// whether it is no worse than its tracked baseline:
//
//	go run ./cmd/checkall                 # everything but buildsys and randprog
//	go run ./cmd/checkall -install        # also install the rebuilt picolibc archive
//	go run ./cmd/checkall -only progtest  # one stage, or several: a,b
//	go run ./cmd/checkall -total 1        # one stage after the other
//	go run ./cmd/checkall -refresh        # take the last run's results as the baselines
//
// Stages that do not depend on each other run side by side, and are reported in
// the order of the list whichever ends first.
//
// It exits 1 when a stage is worse than its baseline or did not finish, and 2
// when it cannot run at all. The full output of each stage is in
// build/checkall/<stage>.log. Run it from the root of the repository.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

type options struct {
	root       string
	jobs       int
	total      int
	install    bool
	buildsys   bool
	framecheck bool
	hybridLD   bool
	randprog   string
	only, skip string
}

func main() {
	var o options
	flag.IntVar(&o.jobs, "j", 4, "parallel jobs of every stage")
	flag.IntVar(&o.total, "total", defaultTotal, "jobs of all the stages that run at the same time; 1 runs one stage after the other")
	flag.BoolVar(&o.install, "install", false, "install the rebuilt picolibc archive and headers into third-party/picolibc/output")
	flag.BoolVar(&o.buildsys, "buildsys", false, "also run cmd/buildsys")
	flag.BoolVar(&o.framecheck, "framecheck", false, "run the test stage with GASTON_FRAMECHECK=1")
	flag.BoolVar(&o.hybridLD, "hybrid-ld", false, "also run the hybrid libc-test modes with gaston as the linker")
	flag.StringVar(&o.randprog, "randprog", "", "also run cmd/randprog with these `seeds`, A-B")
	flag.StringVar(&o.only, "only", "", "run only these `stages`, comma separated")
	flag.StringVar(&o.skip, "skip", "", "do not run these `stages`, comma separated")
	refresh := flag.Bool("refresh", false, "run nothing: copy the last run's results over the tracked baselines and print what changed")
	list := flag.Bool("list", false, "print the stages and their commands, and run nothing")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	root, err := os.Getwd()
	if err == nil {
		_, err = os.Stat(filepath.Join(root, "third-party", "musl", "gaston"))
	}
	if err != nil {
		fatal(fmt.Errorf("run from the repository root: %w", err))
	}
	o.root = root
	if *refresh {
		if err := refreshBaselines(os.Stdout, root, headCommit(root)); err != nil {
			fatal(err)
		}
		return
	}
	stages, err := plan(o)
	if err != nil {
		fatal(err)
	}
	if *list {
		for _, s := range stages {
			if s.skipped {
				fmt.Printf("%-15s (skipped)\n", s.name)
				continue
			}
			var cmds []string
			for _, c := range s.commands {
				cmds = append(cmds, strings.Join(c, " "))
			}
			fmt.Printf("%-15s %s\n", s.name, strings.Join(cmds, " && "))
		}
		return
	}
	// Each stage runs in its own process group, so an interrupt has to be
	// passed on.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ok, err := run(ctx, os.Stdout, root, stages, o.total, execCommand)
	if err != nil {
		fatal(err)
	}
	if !ok {
		os.Exit(1)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "checkall:", err)
	os.Exit(2)
}

// runner runs one command in dir, sends its output to w and returns its error.
type runner func(ctx context.Context, dir string, argv []string, w io.Writer) error

// execCommand kills the whole process group when ctx ends: a harness leaves
// compilers and test programs behind if only it is killed.
func execCommand(ctx context.Context, dir string, argv []string, w io.Writer) error {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, w, w
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 10 * time.Second
	return cmd.Run()
}

// run runs the stages, those that do not depend on each other side by side up
// to total jobs, prints a line for each in their order, and reports whether all
// of them are no worse than their baselines.
func run(ctx context.Context, w io.Writer, root string, stages []stage, total int, do runner) (bool, error) {
	logs := filepath.Join(root, "build", "checkall")
	if err := os.MkdirAll(logs, 0o755); err != nil {
		return false, err
	}
	head := headCommit(root)
	// An error here ends the stages that run.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type outcome struct {
		stage int
		v     verdict
		err   error
	}
	var (
		started  = make([]bool, len(stages))
		done     = make([]bool, len(stages))
		start    = make([]time.Time, len(stages))
		lines    = make([]string, len(stages))
		bad      = make([]bool, len(stages)) // failed, or kept from running by a failure
		outcomes = make(chan outcome, len(stages))
		running  = 0
		printed  = 0
		stopped  = "" // the fatal stage that failed: nothing more is started
		failure  error
	)
	for i, s := range stages {
		if s.skipped {
			started[i], done[i], lines[i] = true, true, fmt.Sprintf("SKIP %-15s\n", s.name)
		}
	}
	for {
		for failure == nil && stopped == "" && ctx.Err() == nil {
			i := startable(stages, started, done, total)
			if i < 0 {
				break
			}
			// What an earlier run left for -refresh is no longer what this tree does.
			if failure = forget(root, stages[i].results); failure != nil {
				cancel()
				break
			}
			started[i], start[i] = true, time.Now()
			running++
			go func() {
				v, err := runStage(ctx, root, filepath.Join(logs, stages[i].name+".log"), stages[i], do)
				outcomes <- outcome{i, v, err}
			}()
		}
		for printed < len(stages) && done[printed] {
			io.WriteString(w, lines[printed])
			printed++
		}
		if running == 0 {
			break
		}
		o := <-outcomes
		running--
		i, s, v := o.stage, stages[o.stage], o.v
		done[i] = true
		if failure == nil && o.err != nil {
			failure = o.err
			cancel()
		}
		// What an interrupt cut short is not a result.
		if failure != nil || ctx.Err() != nil {
			continue
		}
		word := "PASS"
		switch {
		case v.skipped:
			word = "SKIP"
		case !v.ok:
			word, bad[i] = "FAIL", true
		}
		var b strings.Builder
		fmt.Fprintf(&b, "%s %-15s %s (%s)\n", word, s.name, v.summary, time.Since(start[i]).Round(time.Second))
		for _, l := range v.detail {
			fmt.Fprintf(&b, "       %s\n", l)
		}
		lines[i] = b.String()
		if v.complete {
			if failure = remember(root, head, start[i], s.results); failure != nil {
				cancel()
			}
		}
		if !v.ok && s.fatal {
			stopped = s.name
		}
	}
	switch {
	case failure != nil:
		return false, failure
	case ctx.Err() != nil:
		return false, errors.New("interrupted")
	}
	var failed []stage
	for i, s := range stages {
		if i >= printed && !started[i] {
			bad[i], lines[i] = true, fmt.Sprintf("SKIP %-15s %s failed\n", s.name, stopped)
		}
		if i >= printed {
			io.WriteString(w, lines[i])
		}
		if bad[i] {
			failed = append(failed, s)
		}
	}
	fmt.Fprintf(w, "logs: %s\n", logs)
	if len(failed) > 0 {
		fmt.Fprintln(w, rerun(failed))
	}
	return len(failed) == 0, nil
}

// rerun names the stages that did not pass and the command that runs only them.
func rerun(stages []stage) string {
	var names, flags []string
	seen := map[string]bool{}
	for _, s := range stages {
		names = append(names, s.name)
		// A flag, with its value if it has one, goes in once.
		if f := strings.Join(s.flags, " "); f != "" {
			for _, one := range strings.Split(" "+f, " -")[1:] {
				if !seen[one] {
					seen[one] = true
					flags = append(flags, "-"+one)
				}
			}
		}
	}
	list := strings.Join(names, ",")
	return fmt.Sprintf("not passed: %s; rerun only these with: go run ./cmd/checkall %s",
		list, strings.Join(append(flags, "-only", list), " "))
}

// runStage runs the commands of s until one fails, and judges the output.
func runStage(ctx context.Context, root, logPath string, s stage, do runner) (verdict, error) {
	log, err := os.Create(logPath)
	if err != nil {
		return verdict{}, err
	}
	defer log.Close()
	var before string
	if s.unchanged {
		if before, err = treeState(root); err != nil {
			return verdict{}, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	var out strings.Builder
	var failed error
	for _, argv := range s.commands {
		fmt.Fprintf(log, "$ %s\n", strings.Join(argv, " "))
		if failed = do(ctx, root, argv, io.MultiWriter(log, &out)); failed != nil {
			break
		}
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return verdict{summary: fmt.Sprintf("did not finish in %s, see %s", s.timeout, logPath)}, nil
	}
	v := s.judge(out.String(), failed)
	if v.ok && s.unchanged {
		after, err := treeState(root)
		if err != nil {
			return verdict{}, err
		}
		if after != before {
			v = verdict{summary: "the tree changed", detail: clip(changedFiles(before, after))}
		}
	}
	if v.ok && s.compare[0] != "" {
		same, err := sameFile(filepath.Join(root, s.compare[0]), filepath.Join(root, s.compare[1]))
		switch {
		case err != nil:
			v = verdict{summary: err.Error()}
		case !same:
			v = verdict{summary: s.compare[0] + " differs from " + s.compare[1] + " (-install replaces it)"}
		default:
			v.summary += ", the same as the tracked archive"
		}
	}
	if !v.ok {
		if s.stale != "" {
			v.summary += "; " + s.stale
		}
		// With nothing to quote, how the output ends usually says why.
		if len(v.detail) == 0 {
			lines := strings.Split(strings.TrimSpace(out.String()), "\n")
			v.detail = lines[max(len(lines)-3, 0):]
		}
		v.detail = append(v.detail, "see "+logPath)
	}
	return v, nil
}

func sameFile(a, b string) (bool, error) {
	da, err := os.ReadFile(a)
	if err != nil {
		return false, err
	}
	db, err := os.ReadFile(b)
	if err != nil {
		return false, err
	}
	return string(da) == string(db), nil
}

// treeState is what git says of the working tree: one line a file, with the
// hash of what is in it.
func treeState(root string) (string, error) {
	out, err := exec.Command("git", "-C", root, "status", "--porcelain", "--untracked-files=all", "--no-renames").Output()
	if err != nil {
		return "", fmt.Errorf("git status: %w", err)
	}
	var b strings.Builder
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if len(line) < 4 {
			continue
		}
		// A deleted file has no hash.
		hash, _ := exec.Command("git", "-C", root, "hash-object", "--", line[3:]).Output()
		fmt.Fprintf(&b, "%s %s\n", line, strings.TrimSpace(string(hash)))
	}
	return b.String(), nil
}

var statusLine = regexp.MustCompile(`^.. (.*) [0-9a-f]*$`)

// changedFiles names the files whose lines differ between two tree states.
func changedFiles(before, after string) []string {
	removed, added := lineDiff(before, after)
	seen := map[string]bool{}
	var files []string
	for _, l := range append(removed, added...) {
		if m := statusLine.FindStringSubmatch(l); m != nil && !seen[m[1]] {
			seen[m[1]] = true
			files = append(files, m[1])
		}
	}
	return files
}

func headCommit(root string) string {
	out, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
