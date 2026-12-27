package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func stageNames(t *testing.T, o options, ran bool) []string {
	t.Helper()
	stages, err := plan(o)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range stages {
		if !ran || !s.skipped {
			names = append(names, s.name)
		}
	}
	return names
}

func TestPlanOrder(t *testing.T) {
	want := "generate vet archive test crash muslbuild conformance conformance-musl conformance-compile " +
		"libctest-pure libctest-hybrid libctest-dynamic progtest constructs"
	if got := strings.Join(stageNames(t, options{}, true), " "); got != want {
		t.Errorf("stages: %s\nwant:   %s", got, want)
	}
	got := stageNames(t, options{buildsys: true, randprog: "1-9"}, true)
	if tail := strings.Join(got[len(got)-2:], " "); tail != "buildsys randprog" {
		t.Errorf("the optional stages: %s", tail)
	}
	if got := stageNames(t, options{only: "progtest,vet"}, true); !slices.Equal(got, []string{"vet", "progtest"}) {
		t.Errorf("-only: %v", got)
	}
	if got := stageNames(t, options{skip: "test, progtest"}, true); slices.Contains(got, "test") || len(got) != 12 {
		t.Errorf("-skip: %v", got)
	}
	got = stageNames(t, options{hybridLD: true}, true)
	if i := slices.Index(got, "libctest-hybrid-ld"); i < 0 || got[i+1] != "libctest-hybrid" {
		t.Errorf("-hybrid-ld: %v", got)
	}
	for _, o := range []options{{only: "nothing"}, {skip: "buildsys"}} {
		if _, err := plan(o); err == nil {
			t.Errorf("%+v: no error for a stage that is not there", o)
		}
	}
}

func TestPlanCommands(t *testing.T) {
	stages, err := plan(options{jobs: 3, install: true})
	if err != nil {
		t.Fatal(err)
	}
	all := ""
	tracked := 0
	for _, s := range stages {
		for _, c := range s.commands {
			all += strings.Join(c, " ") + "\n"
		}
		for _, r := range s.results {
			tracked++
			if _, err := os.Stat("../../" + r.to); err != nil {
				t.Errorf("%s: baseline %s: %v", s.name, r.to, err)
			}
		}
	}
	// conformance three times, three libctest modes of two files each, progtest.
	if tracked != 10 {
		t.Errorf("%d baselines, want 10", tracked)
	}
	for _, want := range []string{
		"build-native.sh --install\n", "go test -count=1 -p 3 ./...\n",
		"./cmd/conformance -j 3 -libc musl -diff\n", "./cmd/libctest -j 3 -mode hybrid\n",
		"./cmd/progtest -j 3 -diff\n",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no command ends %q in\n%s", want, all)
		}
	}
}

func TestOptionalChecks(t *testing.T) {
	stages, err := plan(options{jobs: 2, framecheck: true, hybridLD: true, buildsys: true})
	if err != nil {
		t.Fatal(err)
	}
	all, stale := "", ""
	var baselines []string
	for _, s := range stages {
		for _, c := range s.commands {
			all += strings.Join(c, " ") + "\n"
		}
		for _, r := range s.results {
			baselines = append(baselines, r.to)
		}
		if s.name == "archive" {
			stale = s.stale
		}
	}
	for _, want := range []string{"env GASTON_FRAMECHECK=1 go test ", "-mode hybrid -ld gaston\n"} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in\n%s", want, all)
		}
	}
	if !slices.Contains(baselines, "third-party/programs/buildsys-config.txt") {
		t.Errorf("-refresh does not take the configure answers: %v", baselines)
	}
	if !strings.Contains(stale, "does not count") {
		t.Errorf("archive without -install: %q", stale)
	}
	for _, o := range []options{{install: true}, {only: "archive"}} {
		stages, err := plan(o)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range stages {
			if s.stale != "" {
				t.Errorf("%+v: %s: %q", o, s.name, s.stale)
			}
		}
	}

	root := t.TempDir()
	write(t, root, "build/a", "new\n")
	write(t, root, "tracked", "old\n")
	s := stage{name: "archive", commands: [][]string{{"x"}}, timeout: time.Minute, judge: judgeExit("fine"),
		compare: [2]string{"build/a", "tracked"}, stale: "what follows does not count"}
	v, err := runStage(context.Background(), root, filepath.Join(root, "log"), s,
		func(context.Context, string, []string, io.Writer) error { return nil })
	if err != nil || v.ok || !strings.HasSuffix(v.summary, "; what follows does not count") {
		t.Errorf("%+v %v", v, err)
	}
}

// The command that reruns stages is one that checkall takes.
func TestRerunCommand(t *testing.T) {
	stages, err := plan(options{jobs: 2, install: true, framecheck: true, buildsys: true, randprog: "1-9"})
	if err != nil {
		t.Fatal(err)
	}
	var picked []stage
	for _, s := range stages {
		if s.name == "test" || s.name == "buildsys" || s.name == "randprog" {
			picked = append(picked, s)
		}
	}
	const want = "go run ./cmd/checkall -j 2 -framecheck -buildsys -randprog 1-9 -only test,buildsys,randprog"
	if got := rerun(picked); !strings.HasSuffix(got, ": "+want) {
		t.Errorf("%s\nwant %s", got, want)
	}
}

// The outputs are cut from those of real runs.
const (
	conformanceOut = `class            c-testsuite   gcc-torture        tinycc
PASS                     218          1605           112
2064 tests in 20s
results: /r/build/conformance/results.txt

changed, neither way: 0

better: 2
  gcc-torture/930406-1: COMPILE-FAIL -> PASS
  gcc-torture/980526-1: COMPILE-FAIL -> PASS

worse: 0
`
	hybridOut = `mode: gcc-tests, runner: the reference's gcc-built runtest
matching the target: 346
mismatches:

against the tracked baseline: 0 better, 0 worse, 0 otherwise changed
mode: gcc-libc, runner: the reference's gcc-built runtest
matching the target: 343

against the tracked baseline: 1 better, 0 worse, 0 otherwise changed
  better  math/fabsl FAIL -> PASS
`
	muslbuildOut = `compiled 1308 of 1308 files, 0 failed
archive: /r/build/libmusl.a
symbols: 1872 of the reference's 1937 are the same, 65 differ as intended, 0 finding(s)
`
	progtestOut     = "zstd PASS\n41 programs in 9m0s\nagainst results.txt: 0 worse\n"
	constructsOut   = "1745 sources, 174 constructs of which 42 used: 67 implemented, 90 ignored, 17 rejected, 0 wrong, 0 undecided\n"
	testOut         = "?   \tgaston/cmd/conformance\t[no test files]\nok  \tgaston/cmd/buildsys\t0.205s\nok  \tgaston\t148.566s\n"
	testFailOut     = "--- FAIL: TestGnuSyntax (0.09s)\nFAIL\tgaston\t148.566s\nok  \tgaston/cmd/buildsys\t0.205s\nFAIL\n"
	archiveOut      = "wrote /r/build/picolibc-ws.x/libgastonc.a (761 objects)\nArchive: /r/build/libgastonc.a\n"
	randprogSkipped = "randprog: skipped: csmith is not installed, so no program was checked\n"
)

func TestJudge(t *testing.T) {
	exit := errors.New("exit status 1")
	buildsys := "better: zlib test: FAIL -> PASS\nagainst third-party/programs/buildsys-config.txt: 0 worse\n" +
		"against third-party/programs/buildsys.txt: 0 worse\n"
	newAnswer := strings.Replace(buildsys, "against third-party/programs/buildsys-config.txt: 0 worse",
		"worse: configure: new difference: zlib define X\nagainst third-party/programs/buildsys-config.txt: 1 worse", 1)
	unread := "worse: configure: xz answered nothing\n" + buildsys
	for out, complete := range map[string]bool{buildsys: true, newAnswer: true, unread: false} {
		if v := judgeBuildsys(out, nil); v.complete != complete {
			t.Errorf("complete=%v for\n%s", v.complete, out)
		}
	}
	for _, c := range []struct {
		name    string
		judge   func(string, error) verdict
		out     string
		err     error
		ok      bool
		summary string
		detail  string
	}{
		{"conformance", judgeConformance, conformanceOut, nil, true, "2 better, 0 worse", ""},
		{"conformance worse", judgeConformance,
			strings.Replace(conformanceOut, "worse: 0", "worse: 1\n  tinycc/1: PASS -> CRASH", 1), exit,
			false, "1 worse", "tinycc/1: PASS -> CRASH"},
		{"conformance died", judgeConformance, "conformance: no tests\n", exit, false, "no verdict", ""},
		{"hybrid", judgeLibctest(2), hybridOut, nil, true, "1 better, 0 worse", "math/fabsl"},
		{"hybrid, one mode", judgeLibctest(2), strings.SplitAfter(hybridOut, "otherwise changed\n")[0], exit,
			false, "no verdict", ""},
		{"libctest worse", judgeLibctest(1),
			"against the tracked baseline: 0 better, 1 worse, 0 otherwise changed\n  worse   api/x PASS -> FAIL\n", exit,
			false, "1 worse", "api/x"},
		{"libctest test gone", judgeLibctest(1),
			"against the tracked baseline: 0 better, 0 worse, 1 otherwise changed\n  changed api/x PASS -> (absent)\n", nil,
			false, "1 otherwise", "api/x"},
		{"muslbuild", judgeMuslbuild, muslbuildOut, nil, true, "1308 of 1308", ""},
		{"muslbuild finding", judgeMuslbuild,
			strings.Replace(muslbuildOut, "0 finding(s)", "1 finding(s)\n  FINDING: foo is missing", 1), exit,
			false, "1 symbol findings", "foo is missing"},
		{"muslbuild file fails", judgeMuslbuild, "compiled 1307 of 1308 files, 1 failed\n", exit, false, "1307 of 1308", ""},
		{"progtest", judgeWorseCount("against results.txt"), progtestOut, nil, true, "0 better, 0 worse", ""},
		{"progtest worse", judgeWorseCount("against results.txt"),
			"worse: lua: PASS -> CRASH\nagainst results.txt: 1 worse\n", exit, false, "1 worse", "worse: lua"},
		{"buildsys", judgeBuildsys, buildsys, nil, true, "1 better, 0 worse; configure answers: 0 better, 0 worse", ""},
		{"buildsys new answer", judgeBuildsys, newAnswer, exit, false, "0 worse; configure answers: 0 better, 1 worse",
			"zlib define X"},
		{"buildsys answered nothing", judgeBuildsys, unread, exit, false, "configure answers: 0 better, 1 worse", "xz"},
		{"buildsys, one comparison", judgeBuildsys, "against third-party/programs/buildsys.txt: 0 worse\n", nil,
			false, "no verdict", ""},
		{"constructs", judgeConstructs, constructsOut, nil, true, "1745 sources", ""},
		{"constructs stale", judgeConstructs, "cmd/constructs/constructs.md is out of date: run with -update\n" + constructsOut,
			exit, false, "1745 sources", "out of date"},
		{"test", judgeTest, testOut, nil, true, "2 packages pass", ""},
		{"test fails", judgeTest, testFailOut, exit, false, "tests fail", "TestGnuSyntax"},
		{"crash", judgeCrash, "    crash_test.go:112: 73000 compilations\n--- PASS: TestNoCrash (99.0s)\n", nil, true, "73000 compilations", ""},
		{"crash fails", judgeCrash, "    crash_test.go:98: panic: x in f y.go:5: 6 times\n        \ta.c -std=c89\n    crash_test.go:112: 73000 compilations\n",
			exit, false, "at 1 places", "panic: x in f"},
		{"crash does not start", judgeCrash, "FAIL gaston [build failed]\n", exit, false, "no verdict", ""},
		{"archive", judgeArchive, archiveOut, nil, true, "761 objects", ""},
		{"archive fails", judgeArchive, "cc: x.c: error\n", exit, false, "failed", "x.c"},
		{"randprog absent", judgeRandprog, randprogSkipped, nil, true, "not installed", ""},
	} {
		v := c.judge(c.out, c.err)
		detail := strings.Join(v.detail, "\n")
		if v.ok != c.ok || !strings.Contains(v.summary, c.summary) || !strings.Contains(detail, c.detail) {
			t.Errorf("%s: ok=%v %q %q, want ok=%v with %q and %q", c.name, v.ok, v.summary, detail, c.ok, c.summary, c.detail)
		}
	}
}

func gitRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.name=t", "-c", "user.email=t@example.invalid",
		"commit", "-q", "--allow-empty", "-m", "x"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	// As in the repository, the run's own files are not part of the tree.
	write(t, root, ".gitignore", "build/\n")
	return root
}

func write(t *testing.T, root, name, data string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRunAndRefresh(t *testing.T) {
	root := gitRepo(t)
	write(t, root, "base/a", "x PASS\ny FAIL\n")
	write(t, root, "base/b", "old\n")
	write(t, root, "src", "1\n")
	var ran []string
	do := func(_ context.Context, dir string, argv []string, w io.Writer) error {
		ran = append(ran, argv[0])
		switch argv[0] {
		case "ok":
			write(t, dir, "build/a", "x PASS\ny PASS\n")
		case "dirty":
			write(t, dir, "src", "2\n")
		case "bad":
			return errors.New("exit status 1")
		}
		return nil
	}
	stages := []stage{
		{name: "one", commands: [][]string{{"ok"}}, timeout: time.Minute, judge: judgeExit("fine"),
			results: []result{{"build/a", "base/a"}, {"build/never-written", "base/b"}}},
		{name: "two", commands: [][]string{{"dirty"}}, timeout: time.Minute, judge: judgeExit("fine"), unchanged: true},
		{name: "three", commands: [][]string{{"bad"}, {"ok"}}, timeout: time.Minute, judge: judgeExit("fine"), fatal: true},
		{name: "four", commands: [][]string{{"ok"}}, timeout: time.Minute, judge: judgeExit("fine")},
	}
	var out strings.Builder
	ok, err := run(context.Background(), &out, root, stages, 1, do)
	if err != nil || ok {
		t.Fatalf("run: ok=%v %v\n%s", ok, err, out.String())
	}
	if got := strings.Join(ran, " "); got != "ok dirty bad" {
		t.Errorf("ran %q", got)
	}
	for _, want := range []string{"PASS one", "FAIL two", "the tree changed", "src\n", "FAIL three", "SKIP four",
		"\nnot passed: two,three,four; rerun only these with: go run ./cmd/checkall -only two,three,four\n"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in\n%s", want, out.String())
		}
	}

	out.Reset()
	if err := refreshBaselines(&out, root, headCommit(root)); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "base/a")); string(got) != "x PASS\ny PASS\n" {
		t.Errorf("base/a: %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "base/b")); string(got) != "old\n" {
		t.Errorf("base/b was touched: %q", got)
	}
	for _, want := range []string{"base/a: 1 lines out, 1 in", "- y FAIL", "+ y PASS"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in\n%s", want, out.String())
		}
	}

	// Results that changed since their run, or are of another commit, stay out.
	write(t, root, "base/a", "kept\n")
	write(t, root, "build/a", "later\n")
	out.Reset()
	if err := refreshBaselines(&out, root, headCommit(root)); err != nil || !strings.Contains(out.String(), "has changed since") {
		t.Errorf("changed results: %v\n%s", err, out.String())
	}
	out.Reset()
	if err := refreshBaselines(&out, root, "0123456789abcdef"); err != nil || !strings.Contains(out.String(), "0123456789: exit status") {
		t.Errorf("unknown commit: %v\n%s", err, out.String())
	}
	if got, _ := os.ReadFile(filepath.Join(root, "base/a")); string(got) != "kept\n" {
		t.Errorf("base/a: %q", got)
	}
}

// A commit made after a run voids only the results that depend on what it
// changed.
func TestRefreshAtAnotherCommit(t *testing.T) {
	root := gitRepo(t)
	commit := func(files ...string) string {
		t.Helper()
		for _, f := range files {
			write(t, root, f, f+" "+headCommit(root)+"\n")
		}
		for _, args := range [][]string{{"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", "x"}} {
			if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
		return headCommit(root)
	}
	to := []string{conformanceDir + "results.txt", muslDir + "causes.txt", programsDir + "results.txt", programsDir + "buildsys.txt"}
	ran := commit("main.go")
	var m []entry
	for i, baseline := range to {
		from := "build/" + strconv.Itoa(i)
		write(t, root, from, "new\n")
		m = append(m, entry{from, baseline, ran, hash([]byte("new\n"))})
	}
	if err := writeManifest(root, m); err != nil {
		t.Fatal(err)
	}
	// taken says which of the baselines -refresh writes at this commit.
	taken := func(head string) (string, string) {
		t.Helper()
		for _, baseline := range to {
			write(t, root, baseline, "old\n")
		}
		var out strings.Builder
		if err := refreshBaselines(&out, root, head); err != nil {
			t.Fatal(err)
		}
		var s []string
		for i, baseline := range to {
			if data, err := os.ReadFile(filepath.Join(root, baseline)); err == nil && string(data) == "new\n" {
				s = append(s, strconv.Itoa(i))
			}
		}
		return strings.Join(s, " "), out.String()
	}
	for _, c := range []struct{ change, want, says string }{
		{"cmd/progtest/main.go", "0 1 3", "cmd/progtest/main.go changed between"},
		{"cmd/buildsys/main.go", "0 1", "cmd/buildsys/main.go changed between"},
		{"main_test.go", "0 1", "nothing they depend on differs"},
		{"third-party/musl/libc-test-deferred.txt", "0", "libc-test-deferred.txt changed between"},
		{"third-party/conformance/skip-feature.txt", "", "skip-feature.txt changed between"},
	} {
		// Each change is added to those before it.
		head := commit(c.change)
		got, out := taken(head)
		if got != c.want || !strings.Contains(out, c.says) || !strings.Contains(out, ran[:10]) || !strings.Contains(out, head[:10]) {
			t.Errorf("after %s: took %q, want %q with %q:\n%s", c.change, got, c.want, c.says, out)
		}
	}
	for _, f := range []string{"parse.go", "libc/stdio.h", "third-party/picolibc/output/lib/libgastonc.a"} {
		if got, err := changedInputs(root, ran, commit(f), "base/a"); err != nil || !slices.Contains(got, f) {
			t.Errorf("%s: %q %v", f, got, err)
		}
	}
}

// Everything the compiler's package imports from here and embeds is an input.
func TestCompilerInputs(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", `{{join .EmbedPatterns "\n"}}{{"\n"}}{{join .Deps "\n"}}`, "gaston").Output()
	if err != nil {
		t.Skipf("go list: %v", err)
	}
	for _, line := range strings.Fields(string(out)) {
		path, local := strings.CutPrefix(line, "gaston/")
		// Of the rest, the embedded files have a dot or a known directory.
		if !local && !strings.HasPrefix(line, "libc/") && !strings.HasPrefix(line, "testdata/") && !strings.HasPrefix(line, "third-party/") {
			continue
		}
		if !slices.ContainsFunc(compilerInputs, func(in string) bool { return path == in || line == in || strings.HasPrefix(line, in+"/") }) {
			t.Errorf("%s is not in compilerInputs", line)
		}
	}
}

func TestStageTimeout(t *testing.T) {
	root := t.TempDir()
	s := stage{name: "slow", commands: [][]string{{"sh", "-c", "sleep 30 & sleep 30"}},
		timeout: 200 * time.Millisecond, judge: judgeExit("fine")}
	start := time.Now()
	v, err := runStage(context.Background(), root, filepath.Join(root, "log"), s, execCommand)
	if err != nil || v.ok || !strings.Contains(v.summary, "did not finish") {
		t.Errorf("%+v %v", v, err)
	}
	// The child of the shell holds the output open unless it was killed too.
	if d := time.Since(start); d > 8*time.Second {
		t.Errorf("took %s: the process group was not killed", d)
	}
}
