package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestAttrConflicts: every pair of the attributes that say something about the
// result of a function, in both orders, on one declaration and on two, for
// three types of the result: gaston warns where gcc does. gcc says some things
// twice and names the type of the result, which gaston does not.
func TestAttrConflicts(t *testing.T) {
	requireInterop(t)
	attrs := []string{"noreturn", "returns_twice", "const", "pure", "malloc", "alloc_size(1)", "alloc_align(1)", "warn_unused_result",
		"[[noreturn]]", "_Noreturn"}
	var lines []string
	for _, result := range []string{"int", "void", "void *"} {
		one := func(attr string) string {
			if strings.HasSuffix(strings.ToLower(attr), "_noreturn") || attr[0] == '[' {
				return fmt.Sprintf("%s %s f%d(int);", attr, result, len(lines))
			}
			return fmt.Sprintf("%s f%d(int) __attribute__((%s));", result, len(lines), attr)
		}
		for i, a := range attrs {
			for j, b := range attrs {
				if a == b {
					continue
				}
				lines = append(lines, one(a)+" "+one(b))
				if i < 8 && j < 8 {
					lines = append(lines, one(a+", "+b), one("[[gnu::"+a+", gnu::"+b+"]]"))
				}
			}
		}
		// The first of three stays, and the last conflicts with both.
		lines = append(lines, one("returns_twice, const")+" "+one("noreturn"),
			one("alloc_align(1), alloc_size(1)")+" "+one("const"), one("const")+" "+one("[[noreturn]]")+" "+one("malloc"))
	}
	// An attribute that is ignored so does nothing: here no warning for a call.
	for _, attrs := range []string{"noreturn, warn_unused_result", "warn_unused_result, noreturn"} {
		lines = append(lines, fmt.Sprintf("int f%[1]d(int) __attribute__((%[2]s)); void g%[1]d(void) { f%[1]d(1); }", len(lines), attrs))
	}
	src := filepath.Join(t.TempDir(), "a.c")
	if err := os.WriteFile(src, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	warning := regexp.MustCompile(`(?m)^[^ ]*a\.c:(\d+)(?::\d+)?: warning: (.*?)(?: \[-W.*\])?$`)
	ofType := regexp.MustCompile(` ignored on (a function|functions) returning '.*`)
	said := func(cc string) [][]string {
		out, err := exec.Command(cc, "-c", "-o", src+".o", src).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", cc, err, out)
		}
		by := make([][]string, len(lines))
		text := strings.NewReplacer("‘", "'", "’", "'").Replace(string(out))
		for _, m := range warning.FindAllStringSubmatch(text, -1) {
			n, _ := strconv.Atoi(m[1])
			by[n-1] = append(by[n-1], ofType.ReplaceAllString(m[2], " ignored on a function that does not return a pointer"))
		}
		for i := range by {
			slices.Sort(by[i])
			by[i] = slices.Compact(by[i])
		}
		return by
	}
	want, got := said("gcc"), said(driverBin(t))
	some := 0
	for i := range lines {
		if some += len(want[i]); !slices.Equal(got[i], want[i]) {
			t.Errorf("%s\n\tgaston %q\n\tgcc    %q", lines[i], got[i], want[i])
		}
	}
	if some < 300 {
		t.Errorf("gcc has only %d warnings", some)
	}
}

// TestAttrConflictKeeps: an attribute that is ignored for the type of the
// result does not keep a later noreturn from counting.
func TestAttrConflictKeeps(t *testing.T) {
	for _, tt := range []struct {
		decl string
		want bool
	}{
		{"int f(int) __attribute__((malloc)); int f(int) __attribute__((noreturn));", true},
		{"void f(int) __attribute__((warn_unused_result, noreturn));", true},
		{"void *f(int) __attribute__((malloc)); void *f(int) __attribute__((noreturn));", false},
	} {
		_, l := parseAttrs(tt.decl + "\n")
		if s := l.symAttrs["f"]; s == nil || s.NoReturn != tt.want {
			t.Errorf("%s: %+v, want NoReturn %v", tt.decl, s, tt.want)
		}
	}
}
