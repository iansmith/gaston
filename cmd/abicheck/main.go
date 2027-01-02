// Command abicheck writes what the gaston of this checkout makes of the things
// that belong to its target: position independent code, every kind of link,
// thread-local storage, the assembler, inline asm, the text mode and what the
// front end knows of the machine. It is a list of digests, as cmd/hostcheck
// writes one, and covers what that and cmd/progtest -objects leave out:
//
//	go run ./cmd/abicheck -o build/abicheck.txt
//
// Two compilers that give the same list, in one directory, make the same
// objects, programs, libraries, link maps and messages of all of it. The list
// says nothing about whether they are right: the tests do.
//
// Every line is of one command: the check, the command or the input, the exit
// status, a digest of each file that it wrote and one of what it said. Errors
// are output like any other. Messages name files, so the two checkouts must
// have the same path.
//
//	-only regexp   the checks whose name matches, to look into a difference
//	-keep dir      leave the files there, under the name of the check
//	-list          the names of the checks
//	-installed dir the compiler is dir/gaston, with its sysroot: build nothing
//
// A list that is too short is an error, as is a check without a line: a run
// that compared nothing must not pass. See minLines.
package main

import (
	"context"
	"crypto/sha256"
	"embed"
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
	"sync/atomic"
	"time"
)

// The inputs that are not files of the repository. They are part of the
// command, so that a checker that was built once keeps them.
//
//go:embed testdata
var testdata embed.FS

func input(name string) string {
	data, err := testdata.ReadFile("testdata/" + name)
	check(err)
	return string(data)
}

// inputLines are the lines of an input.
func inputLines(name string) []string {
	return strings.Split(strings.TrimRight(input(name), "\n"), "\n")
}

// A checker is one run.
type checker struct {
	root      string // the repository
	dir       string // of this run
	gaston    string
	installed string // the directory of it, and of the sysroot
	keep      bool
	limit     time.Duration
	slots     chan struct{}

	mu       sync.Mutex
	lines    []string
	commands atomic.Int64
	panics   atomic.Int64 // messages that lost the trace of a panic
	oneOf    atomic.Int64 // and those that lost a name, see indirectText
	failed   atomic.Int64 // commands with an exit status that is not 0
}

// A work is one check under way, in a directory of its own.
type work struct {
	*checker
	name, dir string
	n         atomic.Int64
}

func main() {
	jobs := flag.Int("j", runtime.NumCPU(), "commands to run in parallel")
	out := flag.String("o", "build/abicheck.txt", "the `file` to write")
	limit := flag.Duration("timeout", 2*time.Minute, "time limit for one command")
	only := flag.String("only", "", "only the checks whose name matches this `regexp`; the list is not complete then")
	keep := flag.String("keep", "", "leave the files in this `directory`")
	installed := flag.String("installed", "", "use the gaston and the sysroot of this `directory` and build none, to look into a difference")
	list := flag.Bool("list", false, "write the names of the checks")
	flag.Parse()
	if *list {
		for _, c := range checks {
			fmt.Println(c.name)
		}
		return
	}
	pattern, err := regexp.Compile(*only)
	check(err)
	root, err := os.Getwd()
	check(err)
	if _, err := os.Stat(filepath.Join(root, corpus)); err != nil {
		fatal("no sources: run third-party/conformance/fetch.sh first, and this from the root of the repository: %v", err)
	}
	check(os.MkdirAll(filepath.Join(root, "build"), 0o755))
	dir := *keep
	if dir == "" {
		dir, err = os.MkdirTemp(filepath.Join(root, "build"), "abicheck.")
		check(err)
		cleanup = func() { os.RemoveAll(dir) }
		defer cleanup()
	} else {
		dir, err = filepath.Abs(dir)
		check(err)
		check(os.Mkdir(dir, 0o755)) // not one that has files
	}
	for _, name := range []string{"GASTON_SYSROOT", "GASTON_RUNTIME", "GASTON_TARGET"} {
		os.Unsetenv(name)
	}
	os.Setenv("LC_ALL", "C")

	// As installed: the sysroot and the default runtime beside the compiler.
	c := &checker{root: root, dir: dir, gaston: filepath.Join(dir, "gaston"), keep: *keep != "", limit: *limit, slots: make(chan struct{}, max(*jobs, 1))}
	start := time.Now()
	if *installed == "" {
		c.installed = dir
		run(root, "go", "build", "-o", c.gaston, ".")
		run(root, "go", "run", "./cmd/muslbuild", "-gaston", c.gaston, "-out", filepath.Join(dir, "musl"),
			"-install", filepath.Join(dir, "musl-sysroot"), "-j", strconv.Itoa(*jobs))
		check(os.Symlink(filepath.Join(root, "libc"), filepath.Join(dir, "libc")))
		check(os.Symlink(filepath.Join(root, "third-party/picolibc/output/lib/libgastonc.a"), filepath.Join(dir, "libgastonc.a")))
		fmt.Printf("  the compiler and its sysroot took %.0f s\n", time.Since(start).Seconds())
	} else {
		c.installed, err = filepath.Abs(*installed)
		check(err)
		c.gaston = filepath.Join(c.installed, "gaston")
	}

	var wg sync.WaitGroup
	ran := 0
	counts := make([]string, len(checks))
	for i, ch := range checks {
		if !pattern.MatchString(ch.name) {
			continue
		}
		ran++
		wg.Go(func() {
			w := &work{checker: c, name: ch.name, dir: filepath.Join(dir, "w", ch.name)}
			check(os.MkdirAll(w.dir, 0o755))
			began := time.Now()
			ch.run(w)
			if *keep == "" {
				os.RemoveAll(w.dir)
			}
			if w.n.Load() == 0 {
				fatal("the check %s has no line", ch.name)
			}
			counts[i] = fmt.Sprintf("  %-14s %6d lines, done after %4.1f s", ch.name, w.n.Load(), time.Since(began).Seconds())
		})
	}
	wg.Wait()
	if ran == 0 {
		fatal("no check matches %q", *only)
	}
	for _, s := range counts {
		if s != "" {
			fmt.Println(s)
		}
	}
	if *only == "" && len(c.lines) < minLines {
		fatal("only %d lines, there have to be %d", len(c.lines), minLines)
	}
	slices.Sort(c.lines)
	check(os.WriteFile(*out, []byte(strings.Join(c.lines, "\n")+"\n"), 0o644))
	fmt.Printf("of %d lines the trace of a panic is not compared, of %d which of several undefined symbols is named\n", c.panics.Load(), c.oneOf.Load())
	fmt.Printf("%d lines of %d commands, %d of which failed as they should or not, from linux/%s in %s (%.0f s)\n",
		len(c.lines), c.commands.Load(), c.failed.Load(), runtime.GOARCH, *out, time.Since(start).Seconds())
}

// line adds a line to the list.
func (w *work) line(format string, args ...any) {
	w.n.Add(1)
	w.mu.Lock()
	defer w.mu.Unlock()
	w.lines = append(w.lines, w.name+" "+strings.ReplaceAll(fmt.Sprintf(format, args...), "\n", `\n`))
}

// each calls f for 0 to n-1, at the same time. The commands wait for a slot.
func (w *work) each(n int, f func(i int)) {
	var wg sync.WaitGroup
	next := atomic.Int64{}
	for range min(n, 4*cap(w.slots)) {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
				f(i)
			}
		})
	}
	wg.Wait()
}

// sub is a directory in that of the check.
func (w *work) sub(name string) string {
	dir := filepath.Join(w.dir, name)
	check(os.MkdirAll(dir, 0o755))
	return dir
}

func write(dir, name, text string) {
	check(os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644))
}

var (
	// A version has the commit in it (pseudo-version from a tag, or devel-<sha>).
	versionText = regexp.MustCompile(`(?:devel-[0-9a-f]{12}|v\d+\.\d+\.\d+(?:-[0-9A-Za-z.]+)?-[0-9a-f]{12})(?:\+dirty)?`)
	// The trace of a panic has the names, lines and addresses of the compiler's
	// own code, which change when that is moved. What the panic says stays, and
	// the exit status.
	panicText = regexp.MustCompile(`(?s)((?:^|\n)panic: .*?)\n\ngoroutine \d+ .*`)
	// In what it says a signal has the address of the code.
	signalText = regexp.MustCompile(`(\n\[signal [^\n]*) pc=0x[0-9a-f]+\]`)
	// Of several such symbols the linker names one, not always the same: it
	// ranges over a map (dynLinker.bind).
	indirectText = regexp.MustCompile(`(undefined symbol ')[^']*' \(referenced by [^)]*\)(; \S* defines it, which another library needs)`)
)

// gaston runs the compiler in dir and returns its exit status and what it said.
func (w *work) gastonIn(dir string, args ...string) (int, string) {
	w.slots <- struct{}{}
	defer func() { <-w.slots }()
	ctx, cancel := context.WithTimeout(context.Background(), w.limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, w.gaston, args...)
	cmd.Dir = dir
	messages, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) || ctx.Err() != nil {
		fatal("%s: %v: %v %v", w.name, args, err, ctx.Err())
	}
	w.commands.Add(1)
	if err != nil {
		w.failed.Add(1)
	}
	text := versionText.ReplaceAllString(w.fixed(string(messages)), "VERSION")
	if panicText.MatchString(text) {
		w.panics.Add(1)
		text = signalText.ReplaceAllString(panicText.ReplaceAllString(text, "$1"), "$1]")
	}
	if indirectText.MatchString(text) {
		w.oneOf.Add(1)
		text = indirectText.ReplaceAllString(text, "${1}ONE'$2")
	}
	return cmd.ProcessState.ExitCode(), text
}

// fixed is a text without the directory of the run, which has a name of its own
// each time.
func (c *checker) fixed(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, c.dir, "DIR"), c.installed, "DIR")
}

// do runs the compiler in dir and writes a line about it, with the digest of
// the file of -o and of the others that are named. name is what the line says,
// or "" for the arguments.
func (w *work) do(dir, name string, args []string, files ...string) bool {
	if name == "" {
		name = strings.Join(args, " ")
	}
	if i := slices.Index(args, "-o"); i >= 0 && i+1 < len(args) && args[i+1] != os.DevNull {
		files = append([]string{args[i+1]}, files...)
	}
	for _, f := range files {
		os.Remove(filepath.Join(dir, f)) // one of a command before this
	}
	status, text := w.gastonIn(dir, args...)
	digests := ""
	for _, f := range files {
		digests += " " + w.fileDigest(filepath.Join(dir, f))
	}
	w.line("%s exit=%d%s messages=%s", name, status, digests, digest([]byte(text)))
	return status == 0
}

// fileDigest is that of a file, or "-" if there is none.
func (w *work) fileDigest(path string) string {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "-"
	}
	check(err)
	return digest([]byte(w.fixed(string(data)))) // a link map names the libraries
}

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func run(dir, name string, args ...string) {
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Stderr = dir, os.Stderr
	if out, err := cmd.Output(); err != nil {
		os.Stdout.Write(out)
		fatal("%s %s: %v", name, strings.Join(args, " "), err)
	}
}

// cleanup removes the directory of the run, also when it fails.
var cleanup = func() {}

func check(err error) {
	if err != nil {
		fatal("%v", err)
	}
}

func fatal(format string, args ...any) {
	fmt.Fprintln(os.Stderr, "abicheck:", fmt.Sprintf(format, args...))
	cleanup()
	os.Exit(1)
}
