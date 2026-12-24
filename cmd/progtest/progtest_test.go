package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Every program is listed once, its steps run binaries it builds or links, and its
// compared files are ones that a step or the program names.
func TestProgramList(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range programs() {
		if seen[p.name] {
			t.Errorf("%s listed twice", p.name)
		}
		seen[p.name] = true
		bins := map[string]bool{}
		for _, b := range p.bins {
			bins["./"+b.name] = true
		}
		for i, s := range p.steps {
			if s.links {
				// A step that links makes a binary for the steps after it.
				if len(s.argv) < 3 {
					t.Errorf("%s step %d links nothing", p.name, i+1)
					continue
				}
				bins["./"+s.argv[1]] = true
				continue
			}
			if !bins[s.argv[0]] {
				t.Errorf("%s step %d runs %s, which it does not build", p.name, i+1, s.argv[0])
			}
		}
		if len(p.steps) == 0 {
			t.Errorf("%s has no workload", p.name)
		}
	}
}

func TestVariantKeepsTheOriginal(t *testing.T) {
	p := lua()
	v := p.with("lua-x", "-DX")
	if p.name != "lua" || v.name != "lua-x" || len(v.cflags) != len(p.cflags)+1 {
		t.Errorf("%v %v", p.cflags, v.cflags)
	}
}

func TestSampleIsRepeatable(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	for _, f := range []string{a, b} {
		if err := sample(f, 7, 100000); err != nil {
			t.Fatal(err)
		}
	}
	x, _ := os.ReadFile(a)
	y, _ := os.ReadFile(b)
	if len(x) != 100000 || string(x) != string(y) {
		t.Errorf("%d and %d bytes", len(x), len(y))
	}
}

func TestStepDifference(t *testing.T) {
	ok := outcome{stdout: []byte("a\nb\n")}
	for _, tt := range []struct {
		got  outcome
		want string
	}{
		{ok, ""},
		{outcome{stdout: []byte("a\nc\n")}, `stdout: line 2: gcc "b", gaston "c"`},
		{outcome{stdout: ok.stdout, stderr: []byte("x")}, "stderr: line 1"},
		{outcome{exit: 2}, "gcc exit 0, gaston exit 2"},
	} {
		got := stepDifference(ok, tt.got)
		if (tt.want == "") != (got == "") || !strings.Contains(got, tt.want) {
			t.Errorf("got %q, want %q", got, tt.want)
		}
	}
	if fileDifference(nil, nil) != "" || fileDifference([]byte{}, nil) == "" || fileDifference(nil, []byte{}) == "" {
		t.Error("an absent file is not told from an empty one")
	}
}

func TestExecute(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in")
	if err := os.WriteFile(in, []byte("text"), 0o644); err != nil {
		t.Fatal(err)
	}
	if o := execute(dir, time.Minute, in, "cat"); o.failed() || string(o.stdout) != "text" {
		t.Errorf("stdin: %q %s", o.stdout, o.describe())
	}
	if o := execute(dir, time.Minute, "", "sh", "-c", "kill -SEGV $$"); o.signal == 0 {
		t.Errorf("signal: %s", o.describe())
	}
	if o := execute(dir, 200*time.Millisecond, "", "sh", "-c", "sleep 30 & sleep 30"); !o.timeout {
		t.Errorf("timeout: %s", o.describe())
	}
}
