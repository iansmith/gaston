// Command constructs surveys what the sources gaston builds for musl say
// beyond plain C89 declarations and statements, and checks it against the
// tracked table of what gaston does with each such construct.
//
// The sources are those of the library that muslbuild compiles and those of
// libc-test. Each is preprocessed by gaston with the options of its build, so
// that what is counted is what gaston is asked to compile. The constructs are:
// every attribute, type qualifier, storage-class and function specifier,
// pragma, __extension__, asm in its four places, _Alignas in its two forms,
// _Static_assert, _Atomic, _Generic, typeof and the like, and every __builtin_,
// __sync_ and __atomic_ name.
//
// Run it from the repository root, after building gaston:
//
//	go run ./cmd/constructs                 check the table
//	go run ./cmd/constructs -update         rewrite the table's counted columns
//	go run ./cmd/constructs -uses '_Atomic' list where one construct is used
//
// The table (-table, default cmd/constructs/constructs.md) has one row for
// each construct. The columns "musl", "libc-test" and "first use" are written
// by -update; the others are written by hand: what C or GCC says the construct
// means, what gaston does with it, and the verdict:
//
//	implemented  gaston gives it its meaning
//	ignored      gaston accepts it and does nothing, which the row justifies
//	rejected     gaston reports an error; no source that is built may use it
//	wrong        gaston accepts it and gets it wrong; none may remain
//
// The check fails when a construct that is used has no row or no verdict,
// when a row says "wrong", when a rejected construct is used, or when the
// counted columns are out of date.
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
	"sort"
	"strings"
	"sync"
	"time"

	"gaston/internal/muslsrc"
	"gaston/internal/rundir"
)

type config struct {
	gaston   string
	musl     string
	overlay  string
	libcTest string
	table    string
	jobs     int
	update   bool
	uses     string
}

// The two sets of sources, in the order of the table's columns.
const (
	inMusl = iota
	inLibcTest
	corpora
)

// unit is one translation unit and the options of its build.
type unit struct {
	corpus int
	path   string
	args   []string
}

func main() {
	var cfg config
	flag.StringVar(&cfg.gaston, "gaston", "build/gaston", "gaston compiler `binary`")
	flag.StringVar(&cfg.musl, "musl", "musl", "vendored musl source `directory`")
	flag.StringVar(&cfg.overlay, "overlay", "third-party/musl/overlay", "tracked overlay `directory`")
	flag.StringVar(&cfg.libcTest, "libc-test", "libc-test", "libc-test source `directory`")
	flag.StringVar(&cfg.table, "table", "cmd/constructs/constructs.md", "the tracked table")
	flag.IntVar(&cfg.jobs, "j", 4, "sources to preprocess in parallel")
	flag.BoolVar(&cfg.update, "update", false, "rewrite the counted columns of the table, and add the rows it lacks")
	flag.StringVar(&cfg.uses, "uses", "", "print every place this `construct` is used, and do nothing else")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	problems, err := run(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "constructs:", err)
		os.Exit(2)
	}
	if problems > 0 {
		os.Exit(1)
	}
}

func run(cfg config) (problems int, err error) {
	work, err := os.MkdirTemp("", "constructs")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(work)

	units, err := allUnits(cfg, work)
	if err != nil {
		return 0, err
	}
	found, err := survey(cfg, units)
	if err != nil {
		return 0, err
	}
	if cfg.uses != "" {
		for _, u := range found.places[cfg.uses] {
			fmt.Printf("%s:%d\n", u.file, u.line)
		}
		return 0, nil
	}

	tab, err := readTable(cfg.table)
	if err != nil {
		return 0, err
	}
	stale := tab.fill(found.stats)
	if cfg.update {
		if err := os.WriteFile(cfg.table, tab.format(), 0o644); err != nil {
			return 0, err
		}
		stale = false
	}
	problems = tab.report(os.Stdout, len(units))
	if stale {
		fmt.Printf("%s is out of date: run with -update\n", cfg.table)
		problems++
	}
	return problems, nil
}

// allUnits lists the sources of the survey.
func allUnits(cfg config, work string) ([]unit, error) {
	var units []unit

	sel, err := muslsrc.Select(cfg.musl)
	if err != nil {
		return nil, err
	}
	for _, f := range sel.Sources(muslsrc.Build) {
		if !strings.HasSuffix(f.Path, ".c") {
			continue
		}
		args := append([]string(nil), muslsrc.TargetFlags...)
		for _, dir := range muslsrc.IncludeDirs(cfg.musl, cfg.overlay) {
			args = append(args, "-I", dir)
		}
		for _, d := range muslsrc.Defines(f.Path) {
			args = append(args, "-D", d)
		}
		units = append(units, unit{inMusl, filepath.Join(cfg.musl, filepath.FromSlash(f.Path)), args})
	}

	// libc-test's Makefile and config.mak.def: every src/*/*.c, with a
	// generated options.h for the api checks.
	user := muslsrc.UserFlags(cfg.musl, cfg.overlay)
	if err := writeOptions(cfg, user, filepath.Join(work, "options.h")); err != nil {
		return nil, err
	}
	tests, err := filepath.Glob(filepath.Join(cfg.libcTest, "src", "*", "*.c"))
	if err != nil {
		return nil, err
	}
	if len(tests) == 0 {
		return nil, fmt.Errorf("no sources under %s", filepath.Join(cfg.libcTest, "src"))
	}
	sort.Strings(tests)
	for _, path := range tests {
		args := []string{"-std=c99", "-I", work, "-I", filepath.Join(cfg.libcTest, "src", "common")}
		args = append(args, user...)
		args = append(args, "-D", "_POSIX_C_SOURCE=200809L", "-D", "_FILE_OFFSET_BITS=64")
		if filepath.Base(filepath.Dir(path)) == "api" {
			args = append(args, "-D", "_XOPEN_SOURCE=700")
		}
		units = append(units, unit{inLibcTest, path, args})
	}
	return units, nil
}

// writeOptions does what libc-test's Makefile does for options.h: the option
// groups <unistd.h> announces, as macros.
func writeOptions(cfg config, flags []string, out string) error {
	in := filepath.Join(cfg.libcTest, "src", "common", "options.h.in")
	text, err := os.ReadFile(in)
	if err != nil {
		return err
	}
	// The Makefile gives it to the compiler on standard input; here it gets
	// a name the compiler takes for C.
	source := out + ".c"
	if err := os.WriteFile(source, text, 0o644); err != nil {
		return err
	}
	pp, err := preprocess(cfg.gaston, unit{path: source, args: flags})
	if err != nil {
		return err
	}
	var b strings.Builder
	started, name := false, ""
	for _, line := range strings.Split(string(pp), "\n") {
		f := strings.Fields(line)
		switch {
		case strings.Contains(line, "optiongroups_unistd_end"):
			started = true
		case !started || len(f) == 0 || strings.HasPrefix(f[0], "#"):
		case name == "" && len(f) == 1:
			name = f[0]
		case name == "":
			fmt.Fprintf(&b, "#define %s %s\n", f[0], f[len(f)-1])
		default:
			fmt.Fprintf(&b, "#define %s %s\n", name, f[len(f)-1])
			name = ""
		}
	}
	if b.Len() == 0 {
		return fmt.Errorf("%s: no option groups", in)
	}
	return os.WriteFile(out, []byte(b.String()), 0o644)
}

// rewritten are the names gaston predefines as macros that stand for
// something else. The survey is of what the sources say, so it takes the
// macros away; the table says what gaston makes of each name.
var rewritten = []string{"__builtin_offsetof", "__builtin_copysignl", "__builtin_issignalingl"}

func preprocess(gaston string, u unit) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	args := []string{"-E"}
	for _, name := range rewritten {
		args = append(args, "-U", name)
	}
	args = append(args, u.args...)
	var stdout, stderr bytes.Buffer
	_, err := rundir.Run(func() *exec.Cmd {
		cmd := exec.CommandContext(ctx, gaston, append(args, u.path)...)
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		return cmd
	})
	if rundir.CannotStart(err) {
		return nil, fmt.Errorf("cannot start %s: %w", gaston, err)
	}
	if err != nil {
		first, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n")
		return nil, fmt.Errorf("%s: %v: %s", u.path, err, first)
	}
	return stdout.Bytes(), nil
}

// stat is what the survey knows about one construct.
type stat struct {
	files [corpora]int // translation units that use it
	first use
}

type findings struct {
	stats  map[string]*stat
	places map[string][]use // of cfg.uses only
}

func before(a, b use) bool {
	if a.file != b.file {
		return a.file < b.file
	}
	return a.line < b.line
}

func survey(cfg config, units []unit) (*findings, error) {
	results := make([][]use, len(units))
	errs := make([]error, len(units))
	var raw sync.Map // file → its pragmas

	next := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < max(cfg.jobs, 1); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				pp, err := preprocess(cfg.gaston, units[i])
				if err != nil {
					errs[i] = err
					continue
				}
				toks, files := tokenize(pp)
				uses := scan(toks)
				for _, file := range files {
					p, ok := raw.Load(file)
					if !ok {
						src, err := os.ReadFile(file)
						if err != nil {
							continue // "<built-in>" and the like
						}
						p, _ = raw.LoadOrStore(file, pragmas(file, src))
					}
					uses = append(uses, p.([]use)...)
				}
				results[i] = uses
			}
		}()
	}
	for i := range units {
		next <- i
	}
	close(next)
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	f := &findings{stats: map[string]*stat{}, places: map[string][]use{}}
	seenPlace := map[use]bool{}
	for i, uses := range results {
		inUnit := map[string]bool{}
		for _, u := range uses {
			u.file = filepath.ToSlash(u.file)
			st := f.stats[u.name]
			if st == nil {
				st = &stat{first: u}
				f.stats[u.name] = st
			}
			if before(u, st.first) {
				st.first = u
			}
			if !inUnit[u.name] {
				inUnit[u.name] = true
				st.files[units[i].corpus]++
			}
			if u.name == cfg.uses && !seenPlace[u] {
				seenPlace[u] = true
				f.places[u.name] = append(f.places[u.name], u)
			}
		}
	}
	for _, p := range f.places {
		sort.Slice(p, func(i, j int) bool { return before(p[i], p[j]) })
	}
	return f, nil
}
