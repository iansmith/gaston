package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The packages for macOS are packages of the list for Linux, from the same
// sources. One that is built with its shared library has a step that looks
// at it, as have those that have one for Linux, and is built with its static
// library alone as well. No step asks a tool for ELF files. What a step
// names of the workloads is there.
func TestMacPackages(t *testing.T) {
	linux := fmt.Sprintf("%+v", packages)
	macPackages := macPackageList()
	if fmt.Sprintf("%+v", packages) != linux {
		t.Error("making the list for macOS changed the one for Linux")
	}
	if err := checkNeeds(macPackages); err != nil {
		t.Error(err)
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range macPackages {
		at := slices.IndexFunc(packages, func(q pkg) bool { return q.name == p.name })
		if at < 0 {
			t.Errorf("%s is no package of the list for Linux", p.name)
			continue
		}
		if p.dir != packages[at].dir {
			t.Errorf("%s is built from %s, and for Linux from %s", p.name, p.dir, packages[at].dir)
		}
		if p.name == "libffi" {
			if len(p.steps) < 2 || p.steps[0].name != "patch" || p.steps[0].input != "buildsys-libffi-darwin.patch" || p.steps[1].name != "configure" {
				t.Errorf("libffi: the first step is %v, want patch then configure", p.steps)
			}
		}
		base, shared := strings.CutSuffix(p.name, "-shared")
		if !slices.ContainsFunc(macPackages, func(q pkg) bool { return q.name == base }) {
			t.Errorf("%s is built with a shared library only", base)
		}
		looksAt := func(s step) bool { return s.name == "library" }
		if looks := slices.ContainsFunc(p.steps, looksAt); looks != (shared || slices.ContainsFunc(packages[at].steps, looksAt)) {
			t.Errorf("%s: that a step looks at a shared library is %v", p.name, looks)
		}
		for _, s := range p.steps {
			if strings.Contains(strings.Join(s.argv, " "), "readelf") {
				t.Errorf("%s %s: readelf reads no file of macOS", p.name, s.name)
			}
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
	// The two baselines name these packages, and say why what is in them
	// is as it is.
	classes, comments, err := readBaseline(filepath.Join(root, "third-party/programs/buildsys-macos.txt"))
	if err != nil {
		t.Fatal(err)
	}
	isPackage := func(name string) bool {
		return slices.ContainsFunc(macPackages, func(p pkg) bool { return p.name == name })
	}
	for key, class := range classes {
		if name, _, _ := strings.Cut(key, " "); !isPackage(name) {
			t.Errorf("buildsys-macos.txt: %s is of no package for macOS", key)
		}
		if class == failed && comments[key] == "" {
			t.Errorf("buildsys-macos.txt: %s fails, and the line does not say why", key)
		}
	}
	for _, p := range macPackages {
		if classes[p.name+" configure"] != pass {
			t.Errorf("buildsys-macos.txt: the configure of %s does not pass", p.name)
		}
	}
	lines, causes, err := readConfigBaseline(filepath.Join(root, "third-party/programs/buildsys-config-macos.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for id := range lines {
		if name, _, _ := strings.Cut(id, " "); !isPackage(name) {
			t.Errorf("buildsys-config-macos.txt: %s is of no package for macOS", id)
		}
		if causes[id] == "" {
			t.Errorf("buildsys-config-macos.txt: %s has no cause", id)
		}
	}
}

// The workflow builds the packages in groups, each a run with -run: every
// package is in one group, for a run with -run misses what is gone of the
// packages that it ran only.
func TestMacGroups(t *testing.T) {
	workflow, err := os.ReadFile("../../.github/workflows/macos.yml")
	if err != nil {
		t.Fatal(err)
	}
	var groups []*regexp.Regexp
	for _, m := range regexp.MustCompile(`(?m)^ +run: (\^.*)$`).FindAllStringSubmatch(string(workflow), -1) {
		groups = append(groups, regexp.MustCompile(m[1]))
	}
	if len(groups) < 2 {
		t.Fatalf("macos.yml has %d groups of packages", len(groups))
	}
	for _, p := range macPackageList() {
		in := 0
		for _, re := range groups {
			if re.MatchString(p.name) {
				in++
			}
		}
		if in != 1 {
			t.Errorf("%s is in %d groups of macos.yml", p.name, in)
		}
	}
}
