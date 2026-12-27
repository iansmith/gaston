// Command muslbuild compiles the vendored musl tree with gaston into
// libmusl.a and the crt objects, and reports what happened to every file.
//
// Run it from the repository root, after building gaston:
//
//	go run ./cmd/muslbuild -gaston build/gaston
//
// Outputs, under -out (default build/), written there when the build is done,
// so that runs in one checkout do not disturb each other:
//
//	musl-obj/           one object per compiled source, mirroring musl/
//	musl-obj-shared/    the same for the shared library, position independent
//	libmusl.a           the src/ objects that compiled
//	libmusl.so          the shared library, which is the loader too, if all of
//	                    its objects compiled
//	crt1.o, …           the crt/ objects that compiled
//	musl-report.txt     ok, failed or skipped for every file of src/ and crt/
//
// A file that fails to compile does not fail the command: the archive is
// partial and the report and summary say by how much. A non-zero exit means
// the build itself could not run.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"gaston/internal/muslsrc"
	"gaston/internal/rundir"
)

type config struct {
	gaston  string // path of the gaston binary
	musl    string // vendored musl tree
	overlay string // tracked overlay
	out     string // output directory
	// Symbols of the gcc-built library, and the intended differences.
	reference, differences string
	install                string // sysroot to write, "" for none
	sysLibDir              string // where programs look for the loader
	noShared               bool
	flags                  []string // more options for the compiler
	jobs                   int
	timeout                time.Duration // per file
}

// result is the outcome for one file of the selection.
type result struct {
	file   muslsrc.File
	err    string // first error line; empty if compiled or skipped
	object string // object written, when the file compiled
}

func (r result) status() string {
	switch {
	case r.file.Class != muslsrc.Build:
		return "skipped"
	case r.err != "":
		return "failed"
	}
	return "ok"
}

type summary struct {
	ok, failed, skipped int
	sources             []muslsrc.File // the selection
	classes             map[muslsrc.Class]int
	archive             string
	shared              string // the shared library, "" if there is none
	report              string
}

func main() {
	var cfg config
	flag.StringVar(&cfg.gaston, "gaston", "build/gaston", "gaston compiler `binary`")
	flag.StringVar(&cfg.musl, "musl", "musl", "vendored musl source `directory`")
	flag.StringVar(&cfg.overlay, "overlay", "third-party/musl/overlay", "tracked overlay `directory`")
	flag.StringVar(&cfg.out, "out", "build", "output `directory`")
	flag.StringVar(&cfg.reference, "reference", "third-party/musl/reference", "`directory` of the reference symbol lists")
	flag.StringVar(&cfg.differences, "differences", "third-party/musl/gaston/symbol-differences.txt", "`file` of intended symbol differences")
	flag.StringVar(&cfg.install, "install", "", "also write a sysroot, which gaston -musl reads, to this `directory`")
	flag.StringVar(&cfg.sysLibDir, "syslibdir", "/lib", "`directory` where programs that gaston links from the sysroot look for the loader (a link to the sysroot's libc.so)")
	flag.BoolVar(&cfg.noShared, "static", false, "do not build the shared library")
	flag.IntVar(&cfg.jobs, "j", runtime.NumCPU(), "parallel compiles")
	flag.DurationVar(&cfg.timeout, "timeout", time.Minute, "time limit for one file")
	flag.Parse()

	sum, err := buildAndPublish(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "muslbuild: %v\n", err)
		os.Exit(1)
	}
	sum.print(os.Stdout)
	if cfg.install != "" {
		if err := installSysroot(cfg, sum); err != nil {
			fmt.Fprintf(os.Stderr, "muslbuild: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("sysroot: %s\n", cfg.install)
	}
	if sum.failed > 0 {
		return // the missing files would be the differences
	}
	findings, err := checkSymbols(os.Stdout, sum.archive, cfg.reference, cfg.differences)
	if err != nil {
		fmt.Fprintf(os.Stderr, "muslbuild: %v\n", err)
	}
	if err == nil && sum.shared != "" {
		var n int
		n, err = checkDynamicSymbols(os.Stdout, sum.shared, filepath.Join(cfg.reference, "libc-so-symbols.txt"))
		findings += n
		if err != nil {
			fmt.Fprintf(os.Stderr, "muslbuild: %v\n", err)
		}
	}
	if err != nil || findings > 0 {
		os.Exit(1)
	}
}

func (s *summary) print(w io.Writer) {
	fmt.Fprintf(w, "classification of src/ and crt/:\n")
	for _, c := range muslsrc.Classes {
		fmt.Fprintf(w, "  %-18s %5d\n", c, s.classes[c])
	}
	fmt.Fprintf(w, "compiled %d of %d files, %d failed\n", s.ok, s.ok+s.failed, s.failed)
	fmt.Fprintf(w, "archive: %s\n", s.archive)
	if s.shared != "" {
		fmt.Fprintf(w, "shared:  %s\n", s.shared)
	}
	fmt.Fprintf(w, "report:  %s\n", s.report)
	if s.failed > 0 {
		fmt.Fprintf(w, "INCOMPLETE: %d file(s) are missing from the archive and crt objects\n", s.failed)
	}
}

// buildAndPublish builds in a directory of this run's own, under cfg.out, and
// then moves the outputs into cfg.out, so that two runs in one checkout do not
// write into each other's files.
func buildAndPublish(cfg config) (*summary, error) {
	out := cfg.out
	if err := os.MkdirAll(out, 0o755); err != nil {
		return nil, err
	}
	stage, err := os.MkdirTemp(out, "muslbuild.run.")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)
	cfg.out = stage
	sum, err := build(cfg)
	if err != nil {
		return nil, err
	}
	err = rundir.Exclusive(out, func() error {
		for _, name := range outputs(sum.sources) {
			if err := rundir.PublishEntry(stage, out, name); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sum.archive = filepath.Join(out, filepath.Base(sum.archive))
	sum.report = filepath.Join(out, filepath.Base(sum.report))
	if sum.shared != "" {
		sum.shared = filepath.Join(out, filepath.Base(sum.shared))
	}
	return sum, nil
}

// installSysroot writes the sysroot of a complete build.
func installSysroot(cfg config, sum *summary) error {
	if sum.failed > 0 {
		return fmt.Errorf("not installing: %d file(s) did not compile", sum.failed)
	}
	var crt []string
	for _, name := range outputs(sum.sources) {
		// The build has a crt object only for those of crt/ that are C.
		if path := filepath.Join(cfg.out, name); strings.HasSuffix(name, ".o") {
			if _, err := os.Stat(path); err == nil {
				crt = append(crt, path)
			}
		}
	}
	// Under the lock of the outputs, so that no other run replaces them.
	return rundir.Exclusive(cfg.out, func() error {
		return muslsrc.Install(cfg.install, cfg.musl, cfg.overlay,
			muslsrc.Built{Archive: sum.archive, Shared: sum.shared, CRT: crt, SysLibDir: cfg.sysLibDir})
	})
}

// outputs names what a build writes into its directory: a file that this build
// did not produce is removed from the published ones.
func outputs(files []muslsrc.File) []string {
	names := []string{"musl-obj", "musl-obj-shared", "libmusl.a", "libmusl.so", "musl-report.txt"}
	for _, f := range files {
		if isCRT(f.Path) && path.Ext(f.Path) == ".c" {
			names = append(names, objectName(path.Base(f.Path)))
		}
	}
	return names
}

func build(cfg config) (*summary, error) {
	if _, err := os.Stat(cfg.gaston); err != nil {
		return nil, fmt.Errorf("gaston binary (run `task build`): %w", err)
	}
	gaston, err := filepath.Abs(cfg.gaston)
	if err != nil {
		return nil, err
	}
	cfg.gaston = gaston
	sel, err := muslsrc.Select(cfg.musl)
	if err != nil {
		return nil, err
	}

	objDir := filepath.Join(cfg.out, "musl-obj")
	archive := filepath.Join(cfg.out, "libmusl.a")

	results := compileAll(cfg, sel.Files, objDir)
	shared, err := buildShared(cfg, sel)
	if err != nil {
		return nil, err
	}

	sum := &summary{
		sources: sel.Files,
		classes: map[muslsrc.Class]int{},
		archive: archive,
		shared:  shared.file,
		report:  filepath.Join(cfg.out, "musl-report.txt"),
	}
	var members []string
	for _, r := range results {
		sum.classes[r.file.Class]++
		switch r.status() {
		case "skipped":
			sum.skipped++
		case "failed":
			sum.failed++
		default:
			sum.ok++
			if !isCRT(r.file.Path) {
				members = append(members, r.object)
				continue
			}
			if err := copyFile(filepath.Join(cfg.out, filepath.Base(r.object)), r.object); err != nil {
				return nil, err
			}
		}
	}

	sum.ok += shared.ok
	sum.failed += len(shared.failed)
	if err := writeReport(sum, append(results, shared.failed...)); err != nil {
		return nil, err
	}
	if len(members) == 0 {
		return nil, fmt.Errorf("no object to archive (see %s)", sum.report)
	}
	members, err = uniqueNames(members, filepath.Join(cfg.out, "musl-members"))
	if err != nil {
		return nil, fmt.Errorf("archive members: %v", err)
	}
	args := append([]string{"-ar", "-o", archive}, members...)
	if out, err := rundir.CombinedOutput(func() *exec.Cmd { return exec.Command(cfg.gaston, args...) }); err != nil {
		return nil, fmt.Errorf("archive: %v: %s", err, out)
	}
	return sum, nil
}

// sharedResult is what became of the shared library.
type sharedResult struct {
	file   string // "" if it was not linked
	ok     int
	failed []result
}

// buildShared compiles the sources of the shared library, each once more as
// position independent code, and links it as musl's Makefile does.
func buildShared(cfg config, sel *muslsrc.Selection) (sharedResult, error) {
	var res sharedResult
	if cfg.noShared {
		return res, nil
	}
	pic := cfg
	pic.flags = append([]string{"-fPIC"}, cfg.flags...)
	var objs []string
	for _, r := range compileAll(pic, sel.SharedSources(), filepath.Join(cfg.out, "musl-obj-shared")) {
		if r.status() == "failed" {
			r.file.Path += " (shared)"
			res.failed = append(res.failed, r)
			continue
		}
		res.ok++
		objs = append(objs, r.object)
	}
	if len(res.failed) > 0 {
		return res, nil
	}
	res.file = filepath.Join(cfg.out, "libmusl.so")
	args := append(muslsrc.SharedLinkFlags(cfg.musl), "-o", res.file)
	args = append(args, objs...)
	if out, err := rundir.CombinedOutput(func() *exec.Cmd { return exec.Command(cfg.gaston, args...) }); err != nil {
		return res, fmt.Errorf("shared library: %v: %s", err, out)
	}
	return res, nil
}

// uniqueNames makes the objects' base names, which become the member names of
// the archive, differ. musl has src/malloc/free.c and
// src/malloc/mallocng/free.c: every object whose base name is not the only one
// is copied into dir under its directory's name and its own, mallocng_free.o.
func uniqueNames(objects []string, dir string) ([]string, error) {
	count := map[string]int{}
	for _, o := range objects {
		count[filepath.Base(o)]++
	}
	out := make([]string, len(objects))
	for i, o := range objects {
		out[i] = o
		if count[filepath.Base(o)] == 1 {
			continue
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
		out[i] = filepath.Join(dir, filepath.Base(filepath.Dir(o))+"_"+filepath.Base(o))
		if err := copyFile(out[i], o); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// compileAll compiles the Build files, cfg.jobs at a time, and returns one
// result per file in selection order.
func compileAll(cfg config, files []muslsrc.File, objDir string) []result {
	results := make([]result, len(files))
	next := make(chan int)
	var wg sync.WaitGroup
	for range max(cfg.jobs, 1) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				results[i] = compile(cfg, files[i], objDir)
			}
		}()
	}
	for i, f := range files {
		if f.Class != muslsrc.Build {
			results[i] = result{file: f}
			continue
		}
		next <- i
	}
	close(next)
	wg.Wait()
	return results
}

func compile(cfg config, f muslsrc.File, objDir string) result {
	r := result{file: f}
	obj := filepath.Join(objDir, filepath.FromSlash(objectName(f.Path)))
	if err := os.MkdirAll(filepath.Dir(obj), 0o755); err != nil {
		r.err = err.Error()
		return r
	}

	// An asm that is not replaced must fail its file, also one that gaston
	// could compile.
	args := append([]string{"-c", "-fno-inline-asm", "-o", obj}, muslsrc.TargetFlags...)
	args = append(args, cfg.flags...)
	if f.Path == "crt/Scrt1.c" || f.Path == "crt/rcrt1.c" {
		args = append(args, "-fPIC") // as in musl's Makefile
	}
	for _, dir := range muslsrc.IncludeDirs(cfg.musl, cfg.overlay) {
		args = append(args, "-I", dir)
	}
	for _, d := range muslsrc.Defines(f.Path) {
		args = append(args, "-D", d)
	}
	args = append(args, filepath.Join(cfg.musl, filepath.FromSlash(f.Path)))

	ctx, cancel := context.WithTimeout(context.Background(), cfg.timeout)
	defer cancel()
	out, err := rundir.CombinedOutput(func() *exec.Cmd { return exec.CommandContext(ctx, cfg.gaston, args...) })
	switch {
	case rundir.CannotStart(err):
		r.err = fmt.Sprintf("cannot start %s: %v", cfg.gaston, err)
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		r.err = fmt.Sprintf("timed out after %s", cfg.timeout)
	case err != nil:
		r.err = firstErrorLine(out, err)
	default:
		r.object = obj
	}
	return r
}

// firstErrorLine picks the line of compiler output that best names a failure.
func firstErrorLine(out []byte, runErr error) string {
	for _, line := range bytes.Split(out, []byte("\n")) {
		s := strings.TrimSpace(string(line))
		if s != "" && !strings.Contains(s, "warning:") {
			return s
		}
	}
	return runErr.Error()
}

func writeReport(sum *summary, results []result) error {
	var b bytes.Buffer
	fmt.Fprintf(&b, "# compiled %d, failed %d, skipped %d\n", sum.ok, sum.failed, sum.skipped)
	fmt.Fprintf(&b, "# status<TAB>file<TAB>detail\n")
	for _, r := range results {
		detail := r.err
		switch r.status() {
		case "skipped":
			detail = string(r.file.Class)
			if r.file.By != "" {
				detail += " " + r.file.By
			}
			detail += ": " + r.file.Reason
		case "ok":
			detail = r.file.Reason
		}
		fmt.Fprintf(&b, "%s\t%s\t%s\n", r.status(), r.file.Path, strings.ReplaceAll(detail, "\t", " "))
	}
	if err := os.MkdirAll(filepath.Dir(sum.report), 0o755); err != nil {
		return err
	}
	return os.WriteFile(sum.report, b.Bytes(), 0o644)
}

func isCRT(rel string) bool { return strings.HasPrefix(rel, "crt/") }

func objectName(rel string) string { return strings.TrimSuffix(rel, path.Ext(rel)) + ".o" }

func copyFile(dst, src string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}
