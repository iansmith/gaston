package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"gaston/internal/rundir"
)

// The single-replacement check: a test that passes with everything built by
// gaston must still pass with any one of those objects taken from gcc.

// checkDefault are tests of three suites that pass a long double nowhere.
var checkDefault = []string{
	"functional/env", "functional/pthread_cancel", "functional/pthread_cond", "functional/popen",
	"functional/qsort", "functional/random", "functional/sem_open", "functional/snprintf",
	"functional/strtol", "functional/time",
	"regression/daemon-failure", "regression/malloc-oom", "regression/pthread_cancel-sem_wait",
	"regression/regexec-nosub", "regression/sigreturn", "regression/printf-fmt-n",
	"math/exp", "math/log", "math/pow", "math/sin",
}

// memberUse finds "lib.a(member.o)" in a map file of GNU ld.
var memberUse = regexp.MustCompile(`([^/\s()]+\.a)\(([^()\s]+)\.o\)`)

// memberName is the name a unit's object has in the mixed archive.
func memberName(unit string) string { return strings.ReplaceAll(unit, "/", "__") }

// pulled lists the units of b that ld took into the program that the map file
// describes.
func (b *bisection) pulled(mapFile string) ([]string, error) {
	data, err := os.ReadFile(mapFile)
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	for _, m := range memberUse.FindAllStringSubmatch(string(data), -1) {
		used[m[1]+" "+m[2]] = true
	}
	in := map[string]bool{}
	for _, u := range b.s.hy.units {
		key := "musl:" + u.key()
		if u.name == crtUnit || used["libc-mixed.a "+memberName(u.name)] {
			in[key] = true
		}
		for _, p := range u.prims {
			if used["libprims.a "+p] {
				in[key] = true
			}
		}
	}
	var out []string
	for _, unit := range b.units {
		kind, name, _ := strings.Cut(unit, ":")
		switch kind {
		case "test":
			in[unit] = true
		case "helper":
			in[unit] = used["libtest.a "+filepath.Base(name)]
		}
		if in[unit] {
			out = append(out, unit)
		}
	}
	return out, nil
}

type checked struct {
	replaced int
	lines    []string // what went wrong
}

func (s *session) checkOne(r *runner, name string) (checked, error) {
	var out checked
	inputs, err := s.l.linkInputs(name)
	if err != nil {
		return out, err
	}
	if inputs == nil {
		out.lines = []string{"no link was attempted"}
		return out, nil
	}
	b, err := s.newBisection(r, inputs, filepath.Join("steps", name))
	if err != nil {
		return out, err
	}
	for _, u := range b.fixed {
		out.lines = append(out.lines, "gaston did not compile "+u)
	}
	b.mapFile = filepath.Join(b.dir, "base.map")
	ok, err := b.passes(nil)
	if err != nil {
		return out, err
	}
	if !ok {
		out.lines = append(out.lines, "fails with nothing replaced, see "+filepath.Join(b.dir, "run.log"))
		return out, nil
	}
	units, err := b.pulled(b.mapFile)
	if err != nil {
		return out, err
	}
	b.mapFile = ""
	for _, u := range units {
		out.replaced++
		if ok, err = b.passes([]string{u}); err != nil {
			return out, err
		}
		if ok {
			continue
		}
		// A test that depends on timing can fail by itself.
		again := 0
		for range 3 {
			if ok, err = b.passes([]string{u}); err != nil {
				return out, err
			}
			if ok {
				again++
			}
		}
		out.lines = append(out.lines, fmt.Sprintf("fails with %s from gcc (passes %d of 3 more runs)", s.hy.describe(u), again))
	}
	return out, nil
}

// check replaces, in each of the tests, one gaston object at a time.
func (s *session) check(stdout io.Writer, tests []test, names []string) (bool, error) {
	var selected []test
	for _, name := range names {
		i := slices.IndexFunc(tests, func(t test) bool { return t.name == name })
		if i < 0 || tests[i].compileOnly {
			return false, fmt.Errorf("no test %q to run", name)
		}
		selected = append(selected, tests[i])
	}
	library, err := longDoubleFuncs(filepath.Join(s.l.ref, "sysroot", "include"))
	if err != nil {
		return false, err
	}
	if err := s.m.build(selected); err != nil {
		return false, err
	}
	for _, name := range names {
		// Either compiler's object of the test or a helper can end up
		// beside the other's.
		for _, object := range []func(string) string{s.l.referenceObject, s.l.object} {
			why, err := testCrossings(s.l, name, library, object)
			if err != nil {
				return false, err
			}
			if len(why) > 0 {
				return false, fmt.Errorf("%s passes a long double (%s): the two compilers' objects do not mix in it", name, strings.Join(why, " "))
			}
		}
	}
	r := s.referenceRunner()

	results := make([]checked, len(names))
	errs := make([]error, len(names))
	next := make(chan int)
	var wg sync.WaitGroup
	for range s.o.jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				results[i], errs[i] = s.checkOne(r, names[i])
			}
		}()
	}
	for i := range names {
		next <- i
	}
	close(next)
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return false, err
	}

	var text strings.Builder
	fmt.Fprintf(&text, "measured on: %s\n", measuredOn(s.root))
	ok, total := true, 0
	for i, name := range names {
		total += results[i].replaced
		verdict := "PASS with each"
		if len(results[i].lines) > 0 {
			ok, verdict = false, "FLIPS"
		}
		fmt.Fprintf(&text, "%s: %d objects replaced one at a time: %s\n", name, results[i].replaced, verdict)
		for _, l := range results[i].lines {
			fmt.Fprintf(&text, "  %s\n", s.l.trimPaths(l))
		}
	}
	fmt.Fprintf(&text, "%d tests, %d single replacements\n", len(names), total)
	published := filepath.Join(s.root, "build", "libctest", "check")
	file := filepath.Join(published, "check.txt")
	if err := rundir.ReplaceFile(file, []byte(text.String())); err != nil {
		return false, err
	}
	fmt.Fprintf(stdout, "%s\nresult: %s\n", text.String(), file)
	return ok, nil
}
