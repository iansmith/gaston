package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The packages for macOS are packages of the list for Linux, from the same
// sources, and each is built with its static library alone and with its
// shared library, which a step looks at. What a step names of the workloads
// is there.
func TestMacPackages(t *testing.T) {
	if err := checkNeeds(macPackages); err != nil {
		t.Error(err)
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range macPackages {
		linux := slices.IndexFunc(packages, func(q pkg) bool { return q.name == p.name })
		if linux < 0 {
			t.Errorf("%s is no package of the list for Linux", p.name)
			continue
		}
		if p.dir != packages[linux].dir {
			t.Errorf("%s is built from %s, and for Linux from %s", p.name, p.dir, packages[linux].dir)
		}
		base, shared := strings.CutSuffix(p.name, "-shared")
		if !slices.ContainsFunc(macPackages, func(q pkg) bool { return q.name == base }) {
			t.Errorf("%s is built with a shared library only", base)
		}
		if looks := slices.ContainsFunc(p.steps, func(s step) bool { return s.name == "library" }); looks != shared {
			t.Errorf("%s: that a step looks at a shared library is %v", p.name, looks)
		}
		for _, s := range p.steps {
			for _, file := range []string{s.input, s.output} {
				if file == "" {
					continue
				}
				if _, err := os.Stat(filepath.Join(root, workloads, file)); err != nil {
					t.Errorf("%s %s: %v", p.name, s.name, err)
				}
			}
		}
	}
	// The compilers of a run for macOS are taken out of what configure
	// answered, as those of a run for Linux are.
	for in, want := range map[string]string{
		"/w/build/buildsys-macos/gaston --target=arm64-apple-macos -dynamiclib": "$CC -dynamiclib",
		"/usr/bin/cc -dynamiclib":                "$CC -dynamiclib",
		"/w/build/buildsys/gaston -musl -shared": "$CC -shared",
		"/usr/bin/ccache":                        "/usr/bin/ccache",
	} {
		if got := compilers.ReplaceAllString(in, "$$CC"); got != want {
			t.Errorf("%q: the compiler taken out gives %q, want %q", in, got, want)
		}
	}
}
