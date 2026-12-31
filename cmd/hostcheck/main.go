// Command hostcheck writes what the gaston of this checkout makes on this
// machine, as one line with a digest for each file that it compiles:
//
//	go run ./cmd/hostcheck -o build/hostcheck.txt
//
// gaston makes the same programs on every host, so the files of two machines
// are the same, line by line. What the programs do is tested on arm64; that a
// gaston on AMD64 makes the same bytes says the same of it. cmd/progtest
// -objects does this for real programs.
//
// Compiled are the default headers' and musl's view of every C file of the
// conformance corpora, and musl itself. A line has the exit status and digests
// of the object and of the messages, so errors and warnings are compared too.
// Messages name files, so the two checkouts must have the same path.
package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const corpus = "third-party/conformance/corpus"

func main() {
	jobs := flag.Int("j", runtime.NumCPU(), "compiles to run in parallel")
	out := flag.String("o", "build/hostcheck.txt", "the `file` to write")
	limit := flag.Duration("timeout", 2*time.Minute, "time limit for one compile")
	flag.Parse()

	root, err := os.Getwd()
	check(err)
	var sources []string
	check(filepath.WalkDir(filepath.Join(root, corpus), func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() && strings.HasSuffix(path, ".c") {
			sources = append(sources, path)
		}
		return err
	}))
	if len(sources) == 0 {
		check(errors.New("no sources: run third-party/conformance/fetch.sh first"))
	}
	check(os.MkdirAll(filepath.Join(root, "build"), 0o755))
	dir, err := os.MkdirTemp(filepath.Join(root, "build"), "hostcheck.")
	check(err)
	defer os.RemoveAll(dir)

	// As installed: the sysroot and the default runtime beside the compiler.
	gaston := filepath.Join(dir, "gaston")
	run(root, "go", "build", "-o", gaston, ".")
	run(root, "go", "run", "./cmd/muslbuild", "-gaston", gaston, "-out", filepath.Join(dir, "musl"),
		"-install", filepath.Join(dir, "musl-sysroot"), "-j", strconv.Itoa(*jobs))
	check(os.Symlink(filepath.Join(root, "libc"), filepath.Join(dir, "libc")))

	var lines []string
	for _, sub := range []string{"musl/musl-obj", "musl-sysroot/lib"} {
		check(filepath.WalkDir(filepath.Join(dir, sub), func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			data, err := os.ReadFile(path)
			rel, _ := filepath.Rel(dir, path)
			lines = append(lines, fmt.Sprintf("musl %s %s", rel, digest(data)))
			return err
		}))
	}

	compiled := make([]string, 2*len(sources))
	slots := make(chan struct{}, max(*jobs, 1))
	var wg sync.WaitGroup
	for i := range compiled {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			src, mode, args := sources[i/2], "default", []string{"--target=aarch64-linux-gnu"}
			if i%2 == 1 {
				mode, args = "musl", []string{"-musl"}
			}
			work := filepath.Join(dir, fmt.Sprint("w", i))
			check(os.Mkdir(work, 0o755))
			defer os.RemoveAll(work)
			ctx, cancel := context.WithTimeout(context.Background(), *limit)
			defer cancel()
			cmd := exec.CommandContext(ctx, gaston, append(args, "-c", "-o", "out.o", src)...)
			cmd.Dir = work
			messages, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			if err != nil && !errors.As(err, &exit) || ctx.Err() != nil {
				check(fmt.Errorf("%s: %v %v", src, err, ctx.Err()))
			}
			// The compiler's directory has a name of its own in each run.
			text := strings.ReplaceAll(string(messages), dir, "DIR")
			object := "-"
			if data, err := os.ReadFile(filepath.Join(work, "out.o")); err == nil {
				object = digest(data)
			}
			rel, _ := filepath.Rel(filepath.Join(root, corpus), src)
			compiled[i] = fmt.Sprintf("%s %s exit=%d %s messages=%s", mode, rel, cmd.ProcessState.ExitCode(), object, digest([]byte(text)))
		})
	}
	wg.Wait()
	lines = append(lines, compiled...)
	slices.Sort(lines)
	check(os.WriteFile(*out, []byte(strings.Join(lines, "\n")+"\n"), 0o644))
	fmt.Printf("%d lines from linux/%s in %s\n", len(lines), runtime.GOARCH, *out)
}

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func run(dir, name string, args ...string) {
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, os.Stdout, os.Stderr
	check(cmd.Run())
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "hostcheck:", err)
		os.Exit(1)
	}
}
