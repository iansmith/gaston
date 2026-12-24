package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"hash/fnv"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// crashSweep is the environment variable that asks TestNoCrash for the larger
// sweep, which cmd/checkall runs: the number of malformed files made of each
// source.
const crashSweep = "GASTON_CRASH_SWEEP"

// crashTimeout is much more than any source here takes, on a busy host too.
const crashTimeout = 60 * time.Second

var crashStds = []string{"c89", "gnu89", "c99", "gnu11", "gnu17", "c2x"}

// crashJob is one compilation: source, whole or changed as the mutation says,
// and options.
type crashJob struct {
	source   string
	mutation int // 0: the whole file; else the number of the change
	opts     []string
}

// TestNoCrash compiles sources with old and new -std, and files made of them
// by cutting them short and by leaving out or doubling a token. What gaston
// says of them does not matter, as long as it says something: a panic, a
// signal or no end within the timeout is a failure.
//
// A panic of _Pragma in the C90 modes had come through every other check, as
// none of them compiles with an old -std.
func TestNoCrash(t *testing.T) {
	sweep := 0
	if v := os.Getenv(crashSweep); v != "" {
		var err error
		if sweep, err = strconv.Atoi(v); err != nil {
			t.Fatalf("%s: %v", crashSweep, err)
		}
	}
	var forms [][]string
	for _, std := range crashStds {
		forms = append(forms, []string{"-std=" + std}, []string{"-std=" + std, "-pedantic"})
	}
	var jobs []crashJob
	for i, source := range crashSources(t, sweep > 0) {
		if sweep > 0 {
			for _, form := range forms {
				jobs = append(jobs, crashJob{source, 0, form})
			}
		} else {
			jobs = append(jobs, crashJob{source, 0, forms[i%len(forms)]})
		}
		for m := range max(sweep, 2) {
			jobs = append(jobs, crashJob{source, m + 1, forms[(i+m)%len(forms)]})
		}
	}

	bin := driverBin(t)
	var mu sync.Mutex
	crashes := map[string][]string{} // by the place that crashed
	next := make(chan crashJob)
	var workers sync.WaitGroup
	for range crashJobs() {
		dir := t.TempDir()
		workers.Go(func() {
			for job := range next {
				if where, how := job.run(bin, dir); where != "" {
					mu.Lock()
					crashes[where] = append(crashes[where], how)
					mu.Unlock()
				}
			}
		})
	}
	for _, job := range jobs {
		next <- job
	}
	close(next)
	workers.Wait()
	for where, how := range crashes {
		slices.SortFunc(how, func(a, b string) int { return len(a) - len(b) })
		t.Errorf("%s: %d times\n\t%s", where, len(how), strings.Join(how[:min(len(how), 3)], "\n\t"))
	}
	t.Logf("%d compilations", len(jobs))
}

// crashJobs is the number of compilations at a time: 4, or -parallel if that
// is less.
func crashJobs() int {
	n := 4
	if f := flag.Lookup("test.parallel"); f != nil {
		if p, err := strconv.Atoi(f.Value.String()); err == nil {
			n = min(n, p)
		}
	}
	return n
}

// crashSources lists the C sources, those of gcc and tinycc only for the sweep.
// The corpora are fetched and not part of the repository: go test does without
// one that is not there, the sweep does not.
func crashSources(t *testing.T, sweep bool) (sources []string) {
	dirs := []string{"testdata", reductionsDir, "third-party/conformance/corpus/c-testsuite"}
	if sweep {
		dirs = append(dirs, "third-party/conformance/corpus/gcc", "third-party/conformance/corpus/tinycc")
	}
	for _, dir := range dirs {
		if _, err := os.Stat(dir); err != nil && !sweep && strings.Contains(dir, "/corpus/") {
			t.Logf("without %s: %v", dir, err)
			continue
		}
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(path, ".c") {
				sources = append(sources, path)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return sources
}

// run compiles the job in dir. It returns the empty string or where gaston
// crashed, and how to make that happen again.
func (job crashJob) run(bin, dir string) (where, how string) {
	how = fmt.Sprintf("%s %s", job.source, strings.Join(job.opts, " "))
	file, err := filepath.Abs(job.source)
	if err != nil {
		return err.Error(), how
	}
	args := append([]string{"-c", "-o", os.DevNull, "-I", filepath.Dir(file)}, job.opts...)
	if job.mutation > 0 {
		src, err := os.ReadFile(file)
		if err != nil {
			return err.Error(), how
		}
		changed, change := mutate(string(src), job.source, job.mutation)
		how += ": " + change
		file = filepath.Join(dir, "m.c")
		if err := os.WriteFile(file, []byte(changed), 0o666); err != nil {
			return err.Error(), how
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), crashTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, append(args, file)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err = cmd.Run()
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return "no end within " + crashTimeout.String(), how
	case err != nil && !errors.As(err, &exit):
		return err.Error(), how
	case err != nil && (exit.ExitCode() != 1 || goCrash.Match(stderr.Bytes())):
		return crashPlace(stderr.String(), exit), how
	}
	return "", ""
}

var (
	goCrash   = regexp.MustCompile(`(?m)^(panic|fatal error|goroutine \d+ .*):`)
	goMessage = regexp.MustCompile(`(?m)^(?:panic|fatal error|runtime): .*`)
	// goFrame is a function of gaston in the trace, but for the ones that only
	// pass a panic on.
	goFrame = regexp.MustCompile(`(?m)^main\.(\S+)\(.*\)\n\t\S*/([^/\s]+\.go:\d+)`)
)

// crashPlace names the panic in the trace and the function that it is of.
func crashPlace(trace string, exit *exec.ExitError) string {
	message := goMessage.FindString(trace)
	if message == "" {
		return exit.String()
	}
	for _, frame := range goFrame.FindAllStringSubmatch(trace, -1) {
		if !strings.Contains(frame[1], ".func") {
			return message + " in " + frame[1] + " " + frame[2]
		}
	}
	return message
}

// someTokens splits a source roughly, which is all that a mutation needs.
var someTokens = regexp.MustCompile(`"(?:[^"\\\n]|\\.)*"|'(?:[^'\\\n]|\\.)*'|[A-Za-z_0-9.]+|[-+*/<>=&|]{2}|[^\s\w]`)

// mutate makes the n-th change of the source name, the same each time: a third
// of them cuts it short, the others leave out one token or have it twice.
func mutate(src, name string, n int) (changed, change string) {
	h := fnv.New64a()
	h.Write([]byte(name))
	random := rand.New(rand.NewPCG(h.Sum64(), uint64(n)))
	tokens := someTokens.FindAllStringIndex(src, -1)
	if n%3 == 1 || len(tokens) == 0 {
		at := random.IntN(len(src) + 1)
		return src[:at], fmt.Sprintf("cut at %d", at)
	}
	tok := tokens[random.IntN(len(tokens))]
	if n%3 == 2 {
		return src[:tok[0]] + src[tok[1]:], fmt.Sprintf("without %q at %d", src[tok[0]:tok[1]], tok[0])
	}
	return src[:tok[1]] + " " + src[tok[0]:], fmt.Sprintf("%q twice at %d", src[tok[0]:tok[1]], tok[0])
}
