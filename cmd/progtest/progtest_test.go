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

// A generator builds a tool with its compiler, runs it and the machine's
// programs in the generated directory, keeps what one prints as a file, and
// says which command failed.
func TestGenerator(t *testing.T) {
	dir := t.TempDir()
	g := generator{src: filepath.Join(dir, "src"), dir: filepath.Join(dir, "gen"), tools: filepath.Join(dir, "tools"),
		cc: filepath.Join(dir, "cc"), limit: time.Minute}
	for _, d := range []string{g.src, g.dir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// A compiler that writes a script: it prints the arguments it was built
	// from, then its own.
	cc := "#!/bin/sh\nwhile [ \"$1\" != -o ]; do shift; done\nout=$2; shift 2\n" +
		"{ echo '#!/bin/sh'; echo \"echo built from $*; echo run with \\\"\\$@\\\" in \\$TMPDIR\"; } > \"$out\"\nchmod +x \"$out\"\n"
	if err := os.WriteFile(g.cc, []byte(cc), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := g.tool("mk", "-DX=1", "mk.c"); err != nil {
		t.Fatal(err)
	}
	if err := g.run("out.h", "./mk", "a", "b c"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(g.dir, "out.h"))
	want := "built from -DX=1 " + g.source("mk.c") + "\nrun with a b c in " + g.tools + "\n"
	if string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if err := g.run("", "sh", "-c", "pwd > where"); err != nil {
		t.Fatal(err)
	}
	if where, _ := os.ReadFile(filepath.Join(g.dir, "where")); strings.TrimSpace(string(where)) != g.dir {
		t.Errorf("the command ran in %s", where)
	}
	err := g.run("", "sh", "-c", "echo broken >&2; exit 3")
	if err == nil || !strings.Contains(err.Error(), "exit 3") || !strings.Contains(err.Error(), "broken") {
		t.Errorf("a failing command: %v", err)
	}
	g.cc = filepath.Join(dir, "no-such-compiler")
	if err := g.tool("bad", "mk.c"); err == nil {
		t.Error("a compiler that does not run: no error")
	}
}

// A program of the list for Linux is in the list for macOS, or is left out
// of it with a reason; and only such a program is left out.
func TestMacProgramList(t *testing.T) {
	mac, linux := map[string]bool{}, map[string]bool{}
	for _, p := range macPrograms() {
		mac[p.name] = true
	}
	for _, p := range programs() {
		linux[p.name] = true
		if reason, left := macLeftOut[p.name]; left == mac[p.name] || left && reason == "" {
			t.Errorf("%s: in the list for macOS: %v; left out: %v, because %q", p.name, mac[p.name], left, reason)
		}
	}
	for name := range macLeftOut {
		if !linux[name] {
			t.Errorf("%s is left out and is no program", name)
		}
	}
}
