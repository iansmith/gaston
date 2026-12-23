package main

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

// testResult is what was learned about one test.
type testResult struct {
	test
	status Status
	signal string

	broken    []brokenObject // BUILDFAIL: objects gaston could not compile
	undefined []string       // symbols the link could not resolve
	linkError string         // a failed link with no undefined symbol
	output    []string       // first lines, when the program ran and failed

	unreliable string // hybrid mode: why the status means nothing
}

type brokenObject struct{ source, message string }

// report is one run, ready to be written.
type report struct {
	mode, runner string
	measuredOn   string // the commit of master the compiler is built from
	musl         string // how much of musl compiled
	results      []testResult
	target       []string
	why          func(symbol string) (file, why string)

	ldDiagnostics []string // hybrid: GNU ld on the whole library
	ldMissing     []string // hybrid: long double files gaston cannot compile
	ldFromGCC     []string // hybrid: compiled by gaston, taken from gcc with them
}

// top bounds the entries of a section; 0 means all.
func limit[T any](s []T, top int) []T {
	if top > 0 && len(s) > top {
		return s[:top]
	}
	return s
}

func (r *report) byName() map[string]testResult {
	m := map[string]testResult{}
	for _, t := range r.results {
		m[t.name] = t
	}
	return m
}

func plural(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", n, noun)
}

// summary writes the counts against the target and returns how many match.
func (r *report) summary(w io.Writer) int {
	byName := r.byName()
	matched, unreliable := 0, 0
	mismatched := map[Status]int{}
	for _, name := range r.target {
		t := byName[name]
		switch {
		case t.unreliable != "":
			unreliable++
		case t.status == Pass:
			matched++
		default:
			mismatched[t.status]++
		}
	}
	all := map[Status]int{}
	for _, t := range r.results {
		all[t.status]++
	}
	fmt.Fprintf(w, "measured on: %s\n", r.measuredOn)
	fmt.Fprintf(w, "mode: %s, runner: %s\n", r.mode, r.runner)
	fmt.Fprintf(w, "musl: %s\n", r.musl)
	fmt.Fprintf(w, "target tests (PASS in the gcc reference, less deferred): %d\n", len(r.target))
	fmt.Fprintf(w, "matching the target: %d\n", matched)
	if r.mode == "hybrid" {
		fmt.Fprintf(w, "unreliable (long double), not counted: %d\n", unreliable)
	}
	fmt.Fprintf(w, "mismatches:")
	for _, s := range []Status{BuildFail, LinkFail, Crash, Fail, Timeout, ""} {
		if mismatched[s] > 0 {
			fmt.Fprintf(w, " %s %d", orAbsent(s), mismatched[s])
		}
	}
	fmt.Fprintf(w, "\nall %d tests:", len(r.results))
	for _, s := range []Status{Pass, BuildFail, LinkFail, Crash, Fail, Timeout} {
		fmt.Fprintf(w, " %s %d", s, all[s])
	}
	fmt.Fprintln(w)
	return matched
}

// causes writes the ranked causes among the target tests that do not match.
func (r *report) causes(w io.Writer, top int) {
	byName := r.byName()
	var bad []testResult
	for _, name := range r.target {
		if t := byName[name]; t.status != Pass && t.unreliable == "" {
			bad = append(bad, t)
		}
	}

	build, files, symbols, other, muslErrors, ran := newRanking(), newRanking(), newRanking(), newRanking(), newRanking(), newRanking()
	whys := map[string]string{}
	for _, t := range bad {
		for _, b := range t.broken {
			build.add(normalize(b.message), t.name, b.source+": "+b.message)
		}
		for _, sym := range t.undefined {
			file, why := r.why(sym)
			files.add(file, t.name, "", sym)
			whys[file] = why
			symbols.add(sym+"  ("+file+")", t.name, "")
			if msg, ok := strings.CutPrefix(why, "does not compile: "); ok {
				muslErrors.add(normalize(msg), t.name, file+": "+msg, file)
			}
		}
		if t.linkError != "" {
			other.add(normalize(t.linkError), t.name, t.linkError)
		}
		switch t.status {
		case Crash, Fail, Timeout:
			key := string(t.status)
			if t.signal != "" {
				key += " (" + t.signal + ")"
			}
			first := ""
			if len(t.output) > 0 {
				first = t.output[0]
				key += ": " + digits.ReplaceAllString(first, "N")
			}
			ran.add(key, t.name, first)
		}
	}

	section := func(title string, rk *ranking, extra func(c cause)) {
		list := rk.ranked()
		fmt.Fprintf(w, "\n== %s (%d)\n", title, len(list))
		for i, c := range limit(list, top) {
			fmt.Fprintf(w, "%3d. %s (%d by this alone)  %s\n", i+1, plural(len(c.Tests), "test"), c.Sole, c.Key)
			if extra != nil {
				extra(c)
			}
			more := ""
			if len(c.Tests) > 6 {
				more = fmt.Sprintf(" and %d more", len(c.Tests)-6)
			}
			fmt.Fprintf(w, "       tests: %s%s\n", strings.Join(c.Tests[:min(len(c.Tests), 6)], " "), more)
		}
	}
	example := func(c cause) {
		if c.Example != "" {
			fmt.Fprintf(w, "       e.g. %s\n", clip(c.Example, 260))
		}
	}
	section("BUILDFAIL: test or helper does not compile, by first error", build, example)
	section("LINKFAIL: musl files whose symbols are missing", files, func(c cause) {
		fmt.Fprintf(w, "       %s\n", clip(whys[c.Key], 260))
		fmt.Fprintf(w, "       undefined: %s\n", strings.Join(limit(c.Details, 12), " "))
	})
	section("musl compile errors behind those files", muslErrors, func(c cause) {
		example(c)
		fmt.Fprintf(w, "       files: %s\n", strings.Join(limit(c.Details, 8), " "))
	})
	section("LINKFAIL: undefined symbols", symbols, nil)
	section("LINKFAIL: other link errors", other, example)
	section("FAIL, CRASH, TIMEOUT: by first output line", ran, nil)

	n := 0
	fmt.Fprintf(w, "\n== output of the tests that ran and did not pass\n")
	for _, t := range bad {
		if t.status != Fail && t.status != Crash && t.status != Timeout {
			continue
		}
		if n++; top > 0 && n > top {
			break
		}
		fmt.Fprintf(w, "%s %s %s\n", t.name, t.status, t.signal)
		for _, l := range limit(t.output, 3) {
			fmt.Fprintf(w, "    %s\n", l)
		}
	}
}

// hybridNotes writes what hybrid mode found about itself.
func (r *report) hybridNotes(w io.Writer, top int) {
	if r.mode != "hybrid" {
		return
	}
	fmt.Fprintf(w, "\n== GNU ld linking every object of the hybrid library: %d diagnostic lines\n", len(r.ldDiagnostics))
	for _, l := range limit(r.ldDiagnostics, top) {
		fmt.Fprintf(w, "  %s\n", clip(l, 260))
	}
	if len(r.ldMissing) > 0 {
		fmt.Fprintf(w, "\n== long double set taken from gcc as a whole, because these do not compile: %s\n",
			strings.Join(r.ldMissing, " "))
		fmt.Fprintf(w, "  %d objects that gaston does compile are taken from gcc with them: %s\n",
			len(r.ldFromGCC), strings.Join(limit(r.ldFromGCC, top), " "))
	}
	var unreliable []string
	for _, t := range r.results {
		if t.unreliable != "" {
			unreliable = append(unreliable, fmt.Sprintf("%s %s (%s)", t.name, t.status, t.unreliable))
		}
	}
	slices.Sort(unreliable)
	fmt.Fprintf(w, "\n== unreliable: long double may cross between gcc and gaston objects (%d)\n", len(unreliable))
	for _, l := range limit(unreliable, top) {
		fmt.Fprintf(w, "  %s\n", l)
	}
}
