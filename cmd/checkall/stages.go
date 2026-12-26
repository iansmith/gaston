package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// result is a file a stage writes and the tracked baseline it is compared with.
type result struct{ from, to string }

type stage struct {
	name     string
	commands [][]string
	timeout  time.Duration
	judge    func(out string, err error) verdict
	results  []result

	unchanged bool      // the commands must leave the tree as it was
	compare   [2]string // two files that must be the same
	fatal     bool      // the stages after it mean nothing if it fails
	stale     string    // what a failure here does to the stages after it
	flags     []string  // what a run of this stage needs beside -only
	after     []string  // stages that must be done before this one starts
	alone     bool      // nothing runs beside it: it writes what others read
	jobs      int       // how many jobs it runs at once
	minutes   int       // about how long it takes: the longest start first
	skipped   bool
}

type verdict struct {
	ok      bool
	skipped bool // the stage could not check anything on this host
	// complete says the stage ran to its end, worse or not, so its result
	// files are whole.
	complete bool
	summary  string
	detail   []string
}

const (
	conformanceDir = "third-party/conformance/"
	muslDir        = "third-party/musl/gaston/"
	programsDir    = "third-party/programs/"
)

const (
	defaultTotal = 12 // of a machine with 16 processors
	buildsysJobs = 2  // of each of the packages it builds at a time
)

// plan lists the stages of a run in the order they are reported, which is
// that of a run one after the other.
func plan(o options) ([]stage, error) {
	j := strconv.Itoa(max(o.jobs, 1))
	cmd := func(s ...string) []string { return s }
	harness := func(name string, args ...string) []string {
		return append([]string{"go", "run", "./cmd/" + name, "-j", j}, args...)
	}
	// Not build/gaston, which libctest replaces when it is done.
	const own = "build/checkall/gaston"
	gaston := cmd("go", "build", "-o", own, ".")

	archive := stage{name: "archive", timeout: 30 * time.Minute, judge: judgeArchive,
		commands: [][]string{cmd("sh", "third-party/picolibc/build-native.sh")},
		compare:  [2]string{"build/libgastonc.a", "third-party/picolibc/output/lib/libgastonc.a"}}
	if o.install {
		archive.commands[0] = append(archive.commands[0], "--install")
		archive.compare, archive.fatal, archive.alone = [2]string{}, true, true
	}

	libctest := func(name, mode string, baselines int, modes ...[2]string) stage {
		s := stage{name: name, timeout: 25 * time.Minute, judge: judgeLibctest(baselines), minutes: 3,
			commands: [][]string{harness("libctest", "-mode", mode)}}
		for _, m := range modes {
			dir, suffix := "build/libctest/"+m[0]+"/", m[1]
			tracked := "libc-test" + suffix + ".txt"
			if suffix == "" {
				tracked = "libc-test-static.txt"
			}
			s.results = append(s.results,
				result{dir + "libc-test-static.txt", muslDir + tracked},
				result{dir + "causes.txt", muslDir + "causes" + suffix + ".txt"})
		}
		return s
	}
	conformance := func(name, suffix string, args ...string) stage {
		return stage{name: name, timeout: 15 * time.Minute, judge: judgeConformance,
			commands: [][]string{harness("conformance", append(args, "-diff")...)},
			results: []result{{"build/conformance/results" + suffix + ".txt",
				conformanceDir + "results" + suffix + ".txt"}}}
	}

	test := cmd("go", "test", "-count=1", "-p", j, "./...")
	if o.framecheck {
		test = append(cmd("env", "GASTON_FRAMECHECK=1"), test...)
	}

	stages := []stage{
		{name: "generate", timeout: 5 * time.Minute, alone: true, judge: judgeExit("the tree is unchanged"), unchanged: true,
			commands: [][]string{cmd("go", "generate", ".")}},
		// It leaves the packages built in go's cache for all that follow.
		{name: "vet", timeout: 10 * time.Minute, alone: true, judge: judgeExit("build and vet pass"),
			commands: [][]string{cmd("go", "build", "./..."), cmd("go", "vet", "./...")}},
		archive,
		// A test reads the build/picolibc-tree that the archive stage writes.
		{name: "test", timeout: 30 * time.Minute, judge: judgeTest, after: []string{"archive"}, minutes: 4,
			commands: [][]string{test}},
		{name: "crash", timeout: 20 * time.Minute, judge: judgeCrash, minutes: 4,
			commands: [][]string{cmd("env", "GASTON_CRASH_SWEEP=12", "go", "test", "-count=1", "-v", "-timeout", "20m", "-parallel", j, "-run", "^TestNoCrash$", ".")}},
		{name: "muslbuild", timeout: 15 * time.Minute, judge: judgeMuslbuild,
			commands: [][]string{gaston, harness("muslbuild", "-gaston", own)}},
		conformance("conformance", ""),
		conformance("conformance-musl", "-musl", "-libc", "musl"),
		conformance("conformance-compile", "-compile", "-compile"),
		libctest("libctest-pure", "pure", 1, [2]string{"pure", ""}),
	}
	// It publishes where libctest-hybrid does, so it runs first and leaves
	// that stage's results, linked by GNU ld, as the ones for -refresh.
	hybrid := libctest("libctest-hybrid", "hybrid", 2,
		[2]string{"gcc-libc", "-gcc-libc"}, [2]string{"gcc-tests", "-gcc-tests"})
	if o.hybridLD {
		hybrid.after = []string{"libctest-hybrid-ld"}
		stages = append(stages, stage{name: "libctest-hybrid-ld", minutes: 3, timeout: 25 * time.Minute, judge: judgeLibctest(2),
			commands: [][]string{harness("libctest", "-mode", "hybrid", "-ld", "gaston")}})
	}
	stages = append(stages,
		hybrid,
		// Dynamic programs, on gaston's libc.so and across with gcc's.
		stage{name: "libctest-dynamic", timeout: 25 * time.Minute, minutes: 3,
			judge:    judgeExit("every dynamic test passes, with gcc's programs and library too"),
			commands: [][]string{harness("libctest", "-mode", "dynamic"), harness("libctest", "-mode", "dynamic-hybrid")}},
		stage{name: "progtest", timeout: 40 * time.Minute, minutes: 9, judge: judgeWorseCount("against results.txt"),
			commands: [][]string{harness("progtest", "-diff")},
			results:  []result{{"build/progtest/results.txt", programsDir + "results.txt"}}},
		stage{name: "constructs", timeout: 10 * time.Minute, judge: judgeConstructs, after: []string{"muslbuild"},
			commands: [][]string{gaston, harness("constructs", "-gaston", own)}},
	)
	// The optional stages are listed only when asked for.
	if o.buildsys {
		// Much of a package's build is one process at a time, configure above
		// all: more packages at once use the jobs better than more jobs for each.
		// Perl's tests alone take most of half an hour so.
		shards := max((o.total-max(o.jobs, 1))/buildsysJobs, 1)
		stages = append(stages, stage{name: "buildsys", timeout: 2 * time.Hour, judge: judgeBuildsys,
			minutes: 20, jobs: shards * buildsysJobs,
			commands: [][]string{{"go", "run", "./cmd/buildsys", "-j", strconv.Itoa(buildsysJobs),
				"-shards", strconv.Itoa(shards), "-timeout", "45m", "-o", "build/buildsys/results.txt"}},
			results: []result{{"build/buildsys/results.txt", programsDir + "buildsys.txt"},
				{"build/buildsys/config.txt", programsDir + "buildsys-config.txt"}}})
	}
	if o.randprog != "" {
		stages = append(stages, stage{name: "randprog", timeout: 2 * time.Hour, minutes: 10, judge: judgeRandprog,
			commands: [][]string{harness("randprog", "-seeds", o.randprog)}})
	}

	var names []string
	for i, s := range stages {
		names = append(names, s.name)
		if s.jobs == 0 {
			stages[i].jobs = max(o.jobs, 1)
		}
	}
	if err := checkOrder(stages); err != nil {
		return nil, err
	}
	parse := func(list string) ([]string, error) {
		var out []string
		for _, n := range strings.Split(list, ",") {
			if n = strings.TrimSpace(n); n == "" {
				continue
			}
			if !slices.Contains(names, n) {
				return nil, fmt.Errorf("no stage %q; the stages are %s", n, strings.Join(names, ", "))
			}
			out = append(out, n)
		}
		return out, nil
	}
	only, err := parse(o.only)
	if err != nil {
		return nil, err
	}
	skip, err := parse(o.skip)
	if err != nil {
		return nil, err
	}
	for i := range stages {
		n := stages[i].name
		stages[i].skipped = len(only) > 0 && !slices.Contains(only, n) || slices.Contains(skip, n)
	}
	// The tests link the tracked archive; the harnesses build their own.
	at := func(name string) *stage { return &stages[slices.Index(names, name)] }
	// A rerun of some stages takes the flags of this run that concern them.
	need := func(name string, given bool, flags ...string) {
		if given && slices.Contains(names, name) {
			at(name).flags = append(at(name).flags, flags...)
		}
	}
	for _, name := range names {
		// 4 is -j's default.
		need(name, o.jobs > 0 && o.jobs != 4, "-j", j)
		need(name, o.total > 0 && o.total != defaultTotal, "-total", strconv.Itoa(o.total))
	}
	need("archive", o.install, "-install")
	need("test", o.framecheck, "-framecheck")
	need("libctest-hybrid-ld", o.hybridLD, "-hybrid-ld")
	need("buildsys", o.buildsys, "-buildsys")
	need("randprog", o.randprog != "", "-randprog", o.randprog)
	if !o.install && !at("test").skipped {
		at("archive").stale = "the test stage after it uses the old tracked archive, so its result does not count"
	}
	return stages, nil
}

// clip keeps the first lines of a long list.
func clip(lines []string) []string {
	const most = 20
	if len(lines) > most {
		return append(lines[:most:most], fmt.Sprintf("... and %d more", len(lines)-most))
	}
	return lines
}

func matching(out, expr string) []string {
	return regexp.MustCompile(`(?m)`+expr).FindAllString(out, -1)
}

func noVerdict(err error) verdict {
	s := "no verdict in its output"
	if err != nil {
		s += " (" + err.Error() + ")"
	}
	return verdict{summary: s}
}

func judgeExit(good string) func(string, error) verdict {
	return func(out string, err error) verdict {
		if err != nil {
			return verdict{summary: "failed: " + err.Error(),
				detail: clip(matching(out, `^(\S+\.go:\d+.*|# .*)$`))}
		}
		return verdict{ok: true, complete: true, summary: good}
	}
}

var archiveCount = regexp.MustCompile(`(\d+) compiled, (\d+) failed|\((\d+) objects\)`)

func judgeArchive(out string, err error) verdict {
	if err != nil {
		lines := strings.Split(strings.TrimSpace(out), "\n")
		return verdict{summary: "the build failed", detail: lines[max(len(lines)-5, 0):]}
	}
	m := archiveCount.FindStringSubmatch(out)
	switch {
	case m == nil:
		return noVerdict(nil)
	case m[2] != "" && m[2] != "0":
		return verdict{summary: m[2] + " files did not compile", detail: clip(matching(out, `^FAIL.*$`))}
	}
	return verdict{ok: true, complete: true, summary: m[1] + m[3] + " objects"}
}

func judgeTest(out string, err error) verdict {
	bad := matching(out, `^(\s*--- FAIL.*|FAIL\b.*|panic:.*)$`)
	passed := len(matching(out, `^ok\s`))
	switch {
	case err != nil || len(bad) > 0:
		return verdict{summary: fmt.Sprintf("tests fail; %d packages pass", passed), detail: clip(bad)}
	case passed == 0:
		return noVerdict(nil)
	}
	return verdict{ok: true, complete: true, summary: fmt.Sprintf("%d packages pass", passed)}
}

var (
	compiledLine = regexp.MustCompile(`(?m)^compiled (\d+) of (\d+) files, (\d+) failed`)
	symbolsLine  = regexp.MustCompile(`(?m)^symbols: .*?(\d+) finding\(s\)`)
)

// judgeCrash reads the larger sweep of TestNoCrash.
func judgeCrash(out string, err error) verdict {
	bad := matching(out, `^\s+crash_test\.go:\d+: .* times$`)
	compiled := matching(out, `\d+ compilations$`)
	switch {
	case len(bad) > 0:
		return verdict{summary: fmt.Sprintf("the compiler crashes at %d places", len(bad)), detail: clip(bad)}
	case err != nil || len(compiled) != 1:
		return noVerdict(err)
	}
	return verdict{ok: true, complete: true, summary: compiled[0] + ", none crashes"}
}

func judgeMuslbuild(out string, err error) verdict {
	c, s := compiledLine.FindStringSubmatch(out), symbolsLine.FindStringSubmatch(out)
	if c == nil {
		return noVerdict(err)
	}
	files := fmt.Sprintf("%s of %s files compile", c[1], c[2])
	switch {
	case c[3] != "0":
		return verdict{summary: files}
	case s == nil:
		return noVerdict(err)
	case s[1] != "0" || err != nil:
		return verdict{summary: files + ", " + s[1] + " symbol findings", detail: clip(matching(out, `^\s*FINDING: .*$`))}
	}
	return verdict{ok: true, complete: true, summary: files + ", no symbol findings"}
}

// section is the lines listed under "title: N" by cmd/conformance.
func section(out, title string) (n int, lines []string, found bool) {
	all := strings.Split(out, "\n")
	for i, l := range all {
		count, ok := strings.CutPrefix(l, title+": ")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(count)
		if err != nil {
			continue
		}
		for _, l := range all[i+1:] {
			if !strings.HasPrefix(l, "  ") {
				break
			}
			lines = append(lines, strings.TrimSpace(l))
		}
		return n, lines, true
	}
	return 0, nil, false
}

func judgeConformance(out string, err error) verdict {
	worse, lines, found := section(out, "worse")
	if !found {
		return noVerdict(err)
	}
	better, _, _ := section(out, "better")
	other, _, _ := section(out, "changed, neither way")
	v := verdict{ok: worse == 0 && err == nil, complete: true,
		summary: fmt.Sprintf("%d better, %d worse, %d otherwise changed", better, worse, other),
		detail:  clip(lines)}
	return v
}

var libctestLine = regexp.MustCompile(`(?m)^against the tracked baseline: (\d+) better, (\d+) worse, (\d+) otherwise changed$`)

// judgeLibctest reads the comparisons of a run, one for each of its modes. A
// test that is new or gone counts as worse: the reference fixes the set.
func judgeLibctest(modes int) func(string, error) verdict {
	return func(out string, err error) verdict {
		found := libctestLine.FindAllStringSubmatch(out, -1)
		if len(found) != modes {
			return noVerdict(err)
		}
		var sums [3]int
		for _, m := range found {
			for i := range sums {
				n, _ := strconv.Atoi(m[i+1])
				sums[i] += n
			}
		}
		gone := matching(out, `^  changed .*\(absent\).*$`)
		worse := matching(out, `^  worse .*$`)
		return verdict{ok: sums[1] == 0 && len(gone) == 0, complete: true,
			summary: fmt.Sprintf("%d better, %d worse, %d otherwise changed", sums[0], sums[1], sums[2]),
			detail:  clip(append(append(worse, gone...), matching(out, `^  better .*$`)...))}
	}
}

// judgeWorseCount reads the "<what>: N worse" that ends a comparison.
func judgeWorseCount(what string) func(string, error) verdict {
	line := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(what) + `: (\d+) worse$`)
	return func(out string, err error) verdict {
		m := line.FindStringSubmatch(out)
		if m == nil {
			return noVerdict(err)
		}
		better := len(matching(out, `^better: .*$`))
		return verdict{ok: m[1] == "0" && err == nil, complete: true,
			summary: fmt.Sprintf("%d better, %s worse", better, m[1]),
			detail:  clip(matching(out, `^(worse|better): .*$`))}
	}
}

var buildsysLine = regexp.MustCompile(`(?m)^against ` + regexp.QuoteMeta(programsDir) +
	`buildsys(-config)?\.txt: (\d+) worse$`)

// judgeBuildsys reads both comparisons of cmd/buildsys: of the results and of
// what configure answered.
func judgeBuildsys(out string, err error) verdict {
	worse := map[string]string{}
	for _, m := range buildsysLine.FindAllStringSubmatch(out, -1) {
		worse[m[1]] = m[2]
	}
	results, ok := worse[""]
	if _, answered := worse["-config"]; !ok || !answered {
		return noVerdict(err)
	}
	// A package without reference answers, or that answered nothing, is not
	// in the count of the config comparison, so the lines are counted.
	config := len(matching(out, `^worse: configure: .*$`))
	unread := len(matching(out, `^worse: configure: .* (has no reference answers|answered nothing).*$`))
	better := len(matching(out, `^better: .*$`))
	betterConfig := len(matching(out, `^better: configure: .*$`))
	return verdict{ok: results == "0" && config == 0 && err == nil,
		// Answers that were not all read would drop lines of the baseline.
		complete: unread == 0,
		summary: fmt.Sprintf("%d better, %s worse; configure answers: %d better, %d worse",
			better-betterConfig, results, betterConfig, config),
		detail: clip(matching(out, `^(worse|better): .*$`))}
}

var constructsLine = regexp.MustCompile(`(?m)^\d+ sources, .*$`)

func judgeConstructs(out string, err error) verdict {
	sum := constructsLine.FindString(out)
	if sum == "" {
		return noVerdict(err)
	}
	if err != nil {
		return verdict{complete: true, summary: sum,
			detail: clip(matching(out, `^.* (is out of date|is used and has no verdict|has no verdict|is wrong|is rejected|has an empty column).*$`))}
	}
	return verdict{ok: true, complete: true, summary: sum}
}

func judgeRandprog(out string, err error) verdict {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	last := lines[len(lines)-1]
	switch {
	case strings.Contains(out, "randprog: skipped"):
		return verdict{ok: true, skipped: true, summary: "csmith is not installed"}
	case err != nil:
		return verdict{summary: "failed: " + err.Error(), detail: lines[max(len(lines)-10, 0):]}
	}
	return verdict{ok: true, complete: true, summary: last}
}
