package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestRunDriver: the driver gets the rules' command line whole, after the
// options of the mode, and none of these when it makes a library.
func TestRunDriver(t *testing.T) {
	dir := t.TempDir()
	echo := filepath.Join(dir, "cc")
	if err := os.WriteFile(echo, []byte("#!/bin/sh\necho \"$*\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := ccConfig{Driver: []string{echo, "-musl"}, DriverCompile: []string{"-fPIE"}, DriverLink: []string{"-pie"}, Timeout: time.Minute}
	out := filepath.Join(dir, "x")
	for _, tt := range []struct{ args, want string }{
		{"-Isrc -fPIC -DSHARED -c -o " + out + " a.c", "-musl -fPIE -Isrc -fPIC -DSHARED -c -o " + out + " a.c"},
		{"-E -", "-musl -fPIE -E -"},
		{"-shared -g -o " + out + " a.lo libtest.a -lm", "-musl -shared -g -o " + out + " a.lo libtest.a -lm"},
		{"-g -rdynamic -o " + out + " a.o libtest.a -lm", "-musl -pie -g -rdynamic -o " + out + " a.o libtest.a -lm"},
	} {
		var b strings.Builder
		if err := cfg.runDriver(strings.Fields(tt.args), &b, &b); err != nil || b.String() != tt.want+"\n" {
			t.Errorf("%s: ran %q, %v, want %q", tt.args, b.String(), err, tt.want)
		}
	}
	data, err := os.ReadFile(out + linkSuffix)
	if err != nil || string(data) != "a.o\nlibtest.a\n" {
		t.Errorf("manifest %q, %v", data, err)
	}
}

func TestMovePrefix(t *testing.T) {
	file := filepath.Join(t.TempDir(), "specs")
	if err := os.WriteFile(file, []byte("-L/a/ref/lib /a/ref/lib/crti.o /a/reference\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := movePrefix(file, "/a/ref", "/b"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(file); string(data) != "-L/b/lib /b/lib/crti.o /a/reference\n" {
		t.Errorf("got %q", data)
	}
	if err := movePrefix(file, "/a/ref", "/b"); err == nil {
		t.Error("a file without the path was accepted")
	}
}

// TestDynamicModes: options that belong to other modes are refused before
// anything is built.
func TestDynamicModes(t *testing.T) {
	for _, tt := range []struct {
		o    options
		want string
	}{
		{options{mode: modeDynamic, ld: "gaston"}, "-ld and -check are for the static modes"},
		{options{mode: modeDynamic, ld: "gnu", check: true}, "-ld and -check are for the static modes"},
		{options{mode: modePure, ld: "gnu", noPIE: true}, "-no-pie is for the dynamic modes"},
		{options{mode: modeDynamic, ld: "gnu", update: true}, "only dynamic-reference has a tracked result file"},
	} {
		tt.o.root, tt.o.jobs = t.TempDir(), 1
		if _, err := run(tt.o, &strings.Builder{}); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%+v: %v, want %q", tt.o, err, tt.want)
		}
	}
}

// TestReferenceDynamic: the tracked file has the tests of loaded libraries.
func TestReferenceDynamic(t *testing.T) {
	ref, err := readResults(filepath.Join("..", "..", "third-party", "musl", "reference", dynamicResults))
	if err != nil {
		t.Fatal(err)
	}
	target := targetSet(ref, nil)
	for _, name := range []string{"functional/dlopen", "functional/tls_align", "functional/tls_align_dlopen",
		"functional/tls_init_dlopen", "regression/tls_get_new-dtv", "math/sin"} {
		if !slices.Contains(target, name) {
			t.Errorf("%s is %s", name, ref[name])
		}
	}
}
