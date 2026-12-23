package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The expected outputs in this file are what gcc 13 -E prints for the same
// input, up to white space.

// ppFiles writes files into a fresh directory, makes it the current directory
// and preprocesses a.c there. It returns the output with each run of white
// space collapsed, and the diagnostics.
func ppFiles(t *testing.T, files map[string]string, includePaths ...string) (out, diags string) {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)

	stderr, err := os.CreateTemp(dir, "stderr")
	if err != nil {
		t.Fatal(err)
	}
	defer stderr.Close()
	saved := os.Stderr
	os.Stderr = stderr
	defer func() { os.Stderr = saved }()
	text, ppErr := newPreprocessorStdInc(includePaths, nil, true).Preprocess(files["a.c"], "a.c")
	stderr.Seek(0, io.SeekStart)
	msgs, err := io.ReadAll(stderr)
	if err != nil {
		t.Fatal(err)
	}
	if ppErr != nil && len(msgs) == 0 {
		t.Errorf("error without a diagnostic: %v", ppErr)
	}
	return strings.Join(strings.Fields(text), " "), string(msgs)
}

// TestPPIncludeRecursion: a file may be included while it is being processed;
// only a recursion that no guard ends is an error.
func TestPPIncludeRecursion(t *testing.T) {
	for _, tt := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"self", map[string]string{
			"a.c": "#include \"s.h\"\nend",
			"s.h": "#ifndef S\n#define S\nbefore\n#include \"s.h\"\nafter\n#endif\n",
		}, "before after end"},
		{"mutual", map[string]string{
			"a.c": "#include \"x.h\"\n#include \"y.h\"\nend",
			"x.h": "#ifndef X\n#define X\nx1\n#include \"y.h\"\nx2\n#endif\n",
			"y.h": "#ifndef Y\n#define Y\ny1\n#include \"x.h\"\ny2\n#endif\n",
		}, "x1 y1 y2 x2 end"},
		{"counted", map[string]string{
			"a.c": "#include \"n.h\"\nend",
			"n.h": "#ifndef A\n#define A\n1\n#include \"n.h\"\n#elif !defined B\n#define B\n2\n#include \"n.h\"\n#endif\n",
		}, "1 2 end"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, diags := ppFiles(t, tt.files)
			if got != tt.want || diags != "" {
				t.Errorf("got %q, want %q; diagnostics: %s", got, tt.want, diags)
			}
		})
	}

	// Including itself twice must not take 2^200 steps to fail.
	_, diags := ppFiles(t, map[string]string{
		"a.c": "#include \"r.h\"\n",
		"r.h": "#include \"r.h\"\n#include \"r.h\"\n",
	})
	if diags != "r.h:1: #include nested depth 200 exceeds maximum of 200\n" {
		t.Errorf("unguarded recursion: diagnostics %q", diags)
	}
}
