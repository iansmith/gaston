package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestResults(t *testing.T) {
	got := testResults("make: Entering\nPASS: tests/b\nFAIL: RunTest\n# FAIL:  1\nSKIP: a\n")
	want := [][2]string{{"RunTest", "FAIL"}, {"a", "SKIP"}, {"tests/b", "PASS"}}
	if !slices.Equal(got, want) {
		t.Errorf("testResults = %v, want %v", got, want)
	}
	// GNU make's driver.
	got = testResults("options/dash-n ......... ok     (6 passed)\nfeatures/load .... N/A\n" +
		"targets/WAIT ........ FAILED (13/14 passed)\nRunning tests ... done\n")
	want = [][2]string{{"features/load", "SKIP"}, {"options/dash-n", "PASS"}, {"targets/WAIT", "FAIL"}}
	if !slices.Equal(got, want) {
		t.Errorf("testResults = %v, want %v", got, want)
	}
	// curl's driver.
	got = testResults("PASS: 1300 - llist unit tests\nFAIL: 1601 - MD5: of a - b\nFAIL: 2 errors - see above\n")
	want = [][2]string{{"1300", "PASS"}, {"1601", "FAIL"}}
	if !slices.Equal(got, want) {
		t.Errorf("testResults = %v, want %v", got, want)
	}
	// A test that a build runs twice is one.
	got = testResults("PASS: a\nFAIL: b\nPASS: a\nFAIL: b\n")
	want = [][2]string{{"a", "PASS"}, {"b", "FAIL"}}
	if !slices.Equal(got, want) {
		t.Errorf("testResults = %v, want %v", got, want)
	}
	// Autotest.
	got = testResults("  2: decompressing from stdin      ok\n 18: compress: bzip2      skipped (testsuite.at:243)\n" +
		"101: a b   FAILED (x.at:7)\n102: c     expected failure (y.at:9)\n217 tests were successful.\n")
	want = [][2]string{{"autotest-002", "PASS"}, {"autotest-018", "SKIP"}, {"autotest-101", "FAIL"}, {"autotest-102", "XFAIL"}}
	if !slices.Equal(got, want) {
		t.Errorf("testResults = %v, want %v", got, want)
	}
	log := "Test 1: a\nTest 8: b\nSegmentation fault\n"
	if first, last := failedAt(log, false), failedAt(log, true); first != "@1" || last != "@8" {
		t.Errorf("failedAt = %q and %q", first, last)
	}
}

func TestCompare(t *testing.T) {
	path := filepath.Join(t.TempDir(), "base")
	if err := os.WriteFile(path, []byte("# about\na make PASS\na check FAIL@8  # frame size\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tracked, comments, err := readBaseline(path)
	if err != nil || comments["a check"] != "frame size" {
		t.Fatalf("readBaseline: %v, %v", comments, err)
	}
	for _, c := range []struct {
		results []result
		worse   int
	}{
		{[]result{{"a", "make", pass}, {"a", "check", "FAIL@8"}}, 0},
		{[]result{{"a", "make", pass}, {"a", "check", pass}}, 0},
		{[]result{{"a", "make", pass}, {"a", "check", "FAIL@3"}}, 1},
		{[]result{{"a", "make", failed}, {"a", "check", notRun}}, 2},
		{[]result{{"a", "make", pass}}, 1},
		{[]result{{"a", "make", pass}, {"a", "check", "FAIL@8"}, {"a", "new", failed}}, 1},
	} {
		if worse := compare(io.Discard, tracked, c.results, nil); worse != c.worse {
			t.Errorf("%v: %d worse, want %d", c.results, worse, c.worse)
		}
	}
	// With -run, what is gone is missed of the packages that ran only.
	for ran, worse := range map[string]int{"a": 1, "b": 0} {
		if got := compare(io.Discard, tracked, []result{{"a", "make", pass}}, map[string]bool{ran: true}); got != worse {
			t.Errorf("a run of %s: %d worse, want %d", ran, got, worse)
		}
	}
	want := "a check FAIL@8  # frame size\n"
	if got := format([]result{{"a", "check", "FAIL@8"}}, comments); got[len(got)-len(want):] != want {
		t.Errorf("format = %q", got)
	}
}

func TestSelectPackages(t *testing.T) {
	got, err := selectPackages("^libpng$")
	if err != nil || len(got) != 2 || got[0].name != "zlib" || got[1].name != "libpng" {
		t.Errorf("selectPackages(libpng) = %v, %v", got, err)
	}
}

func TestPackageTimeLimit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	log := filepath.Join(t.TempDir(), "log")
	for _, c := range []struct{ argv, class string }{{"sleep 10", timedOut}, {"true", timedOut}} {
		if class, _ := execute(ctx, t.TempDir(), log, nil, []string{"sh", "-c", c.argv}, ""); class != c.class {
			t.Errorf("%s: %s, want %s", c.argv, class, c.class)
		}
	}
}

func TestWholeSeconds(t *testing.T) {
	for d, want := range map[time.Duration]time.Duration{300 * time.Millisecond: time.Second, time.Second: time.Second, 1100 * time.Millisecond: 2 * time.Second} {
		if got := wholeSeconds(d); got != want {
			t.Errorf("wholeSeconds(%v) = %v, want %v", d, got, want)
		}
	}
}

// A step with an output file passes on exactly that output.
func TestStepOutput(t *testing.T) {
	root := t.TempDir()
	workloads := filepath.Join(root, "third-party/programs/workloads")
	if err := os.MkdirAll(workloads, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"in": "a\nb\n", "same": "a\nb\n", "part": "a\n"} {
		if err := os.WriteFile(filepath.Join(workloads, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := &config{root: root, dir: t.TempDir(), timeout: time.Minute}
	if err := os.MkdirAll(filepath.Join(cfg.dir, "log"), 0o755); err != nil {
		t.Fatal(err)
	}
	for output, class := range map[string]string{"same": pass, "part": failed} {
		got := cfg.build(t.TempDir(), pkg{name: output, steps: []step{
			{name: "run", argv: []string{"sh", "-c", "cat"}, input: "in", output: output}}})
		if len(got) != 1 || got[0].class != class {
			t.Errorf("%s: %v, want %s", output, got, class)
		}
	}
}
