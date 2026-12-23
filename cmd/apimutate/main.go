// Command apimutate measures what libc-test's api/ tests prove when gaston
// compiles them. Such a test only checks that a header declares what it should,
// so it means something only if the compiler rejects a wrong declaration.
//
// Each check is changed in every way listed in mutate.go, one at a time, and
// both compilers get the file: gcc -pedantic-errors as libc-test runs it, and
// gaston. The report lists each change on which they disagree.
//
//	go run ./cmd/apimutate [-v] [-sample n] [file.c ...]
//
// It needs build/gaston and the gcc reference build (third-party/musl).
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gaston/internal/muslsrc"
)

func main() {
	gaston := flag.String("gaston", "build/gaston", "gaston `binary`")
	gcc := flag.String("gcc", "build/musl-ref/sysroot/bin/musl-gcc", "reference `compiler`")
	options := flag.String("options", "build/musl-ref/tests/common", "`directory` of libc-test's options.h")
	verbose := flag.Bool("v", false, "print the first error of the compiler that rejects")
	sample := flag.Int("sample", 0, "only `n` changes, spread over the files")
	jobs := flag.Int("j", min(4, runtime.NumCPU()), "parallel compiles")
	flag.Parse()

	files := flag.Args()
	if len(files) == 0 {
		files, _ = filepath.Glob("libc-test/src/api/*.c")
	}
	common := []string{"-std=c99", "-D", "_POSIX_C_SOURCE=200809L", "-D", "_XOPEN_SOURCE=700",
		"-D", "_FILE_OFFSET_BITS=64", "-I", *options, "-pedantic-errors"}
	compilers := [2]compiler{
		{"gcc", append([]string{*gcc, "-fsyntax-only", "-fno-builtin"}, common...)},
		{"gaston", append(append([]string{*gaston, "-c", "-o", os.DevNull}, common...),
			muslsrc.UserFlags("musl", "third-party/musl/overlay")...)},
	}
	if err := run(files, compilers, *sample, *jobs, *verbose); err != nil {
		fmt.Fprintln(os.Stderr, "apimutate:", err)
		os.Exit(1)
	}
}

type compiler struct {
	name string
	args []string
}

// compile returns the first error line for src, "" if it is accepted.
func (c compiler) compile(dir string, id int, src string) (string, error) {
	name := filepath.Join(dir, fmt.Sprint(c.name, id, ".c"))
	if err := os.WriteFile(name, []byte(src), 0o644); err != nil {
		return "", err
	}
	defer os.Remove(name)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, c.args[0], append(c.args[1:len(c.args):len(c.args)], name)...).CombinedOutput()
	if err == nil {
		return "", nil
	}
	if _, ok := err.(*exec.ExitError); !ok || ctx.Err() != nil || bytes.Contains(out, []byte("panic:")) {
		return "", fmt.Errorf("%s: %v\n%s", c.name, err, out)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, "error") || c.name == "gaston" && line != "" {
			return line, nil
		}
	}
	return "error", nil
}

// mutant is a test file with one check changed.
type mutant struct {
	file, kind, line, src string
	errs                  [2]string
}

func run(files []string, compilers [2]compiler, sample, jobs int, verbose bool) error {
	var unchanged []*mutant
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		unchanged = append(unchanged, &mutant{file: filepath.Base(f), src: string(data)})
	}
	dir, err := os.MkdirTemp("", "apimutate")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	if err := compileAll(dir, compilers, unchanged, jobs); err != nil {
		return err
	}
	for _, m := range unchanged {
		if err := dropBadLines(dir, compilers, m); err != nil {
			return err
		}
	}
	var all []*mutant
	for _, m := range unchanged {
		if m.errs != [2]string{} {
			fmt.Printf("left out: %s, unchanged: gcc %q, gaston %q\n", m.file, m.errs[0], m.errs[1])
			continue
		}
		all = append(all, mutants(m.file, m.src)...)
	}
	if sample > 0 && sample < len(all) {
		some := make([]*mutant, sample)
		for i := range some {
			some[i] = all[i*len(all)/sample]
		}
		all = some
	}
	if err := compileAll(dir, compilers, all, jobs); err != nil {
		return err
	}
	return report(all, verbose)
}

// errorLine finds the line in gcc's message.
var errorLine = regexp.MustCompile(`^\S+/gcc0\.c:(\d+):`)

// dropBadLines takes the checks that gcc rejects out of a file: musl lacks two
// constants of <unistd.h>. A file with an error in a header stays as it is.
func dropBadLines(dir string, compilers [2]compiler, m *mutant) error {
	for m.errs[0] != "" {
		msg, err := compilers[0].compile(dir, 0, m.src)
		if err != nil {
			return err
		}
		at := errorLine.FindStringSubmatch(msg)
		if at == nil {
			return nil
		}
		n, _ := strconv.Atoi(at[1])
		lines := strings.Split(m.src, "\n")
		fmt.Printf("left out: %s of %s, which gcc rejects\n", strings.TrimSpace(lines[n-1]), m.file)
		m.src = strings.Join(append(append([]string(nil), lines[:n-1]...), lines[n:]...), "\n")
		for i, c := range compilers {
			if m.errs[i], err = c.compile(dir, 0, m.src); err != nil {
				return err
			}
		}
	}
	return nil
}

// compileAll compiles every file with both compilers.
func compileAll(dir string, compilers [2]compiler, all []*mutant, jobs int) error {
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failure error
	next := make(chan int)
	for i := 0; i < jobs; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				for c := range compilers {
					var err error
					if all[i].errs[c], err = compilers[c].compile(dir, i, all[i].src); err != nil {
						mu.Lock()
						failure = err
						mu.Unlock()
					}
				}
			}
		}()
	}
	for i := range all {
		next <- i
	}
	close(next)
	wg.Wait()
	return failure
}

func report(all []*mutant, verbose bool) error {
	type count struct{ total, rejected, missed, wrong int }
	counts := map[string]*count{}
	var kinds []string
	disagree := 0
	for _, m := range all {
		k := counts[m.kind]
		if k == nil {
			k = &count{}
			counts[m.kind] = k
			kinds = append(kinds, m.kind)
		}
		k.total++
		gcc, gaston := m.errs[0], m.errs[1]
		if gcc != "" {
			k.rejected++
		}
		var verdict, why string
		switch {
		case gcc != "" && gaston == "":
			k.missed++
			verdict, why = "gaston accepts", gcc
		case gcc == "" && gaston != "":
			k.wrong++
			verdict, why = "gaston rejects", gaston
		default:
			continue
		}
		disagree++
		fmt.Printf("%s\t%s\t%s\t%s\n", verdict, m.kind, m.file, m.line)
		if verbose {
			fmt.Printf("\t%s\n", why)
		}
	}
	sort.Strings(kinds)
	fmt.Printf("%-22s %7s %13s %15s %15s\n", "change", "checks", "gcc rejects", "gaston accepts", "gaston rejects")
	fmt.Printf("%-22s %7s %13s %15s %15s\n", "", "", "", "what gcc rejects", "what gcc accepts")
	sum := count{}
	for _, name := range kinds {
		k := counts[name]
		fmt.Printf("%-22s %7d %13d %15d %15d\n", name, k.total, k.rejected, k.missed, k.wrong)
		sum.total, sum.rejected, sum.missed, sum.wrong = sum.total+k.total, sum.rejected+k.rejected, sum.missed+k.missed, sum.wrong+k.wrong
	}
	fmt.Printf("%-22s %7d %13d %15d %15d\n", "all", sum.total, sum.rejected, sum.missed, sum.wrong)
	if disagree > 0 {
		return fmt.Errorf("the compilers disagree on %d of %d files", disagree, len(all))
	}
	return nil
}
