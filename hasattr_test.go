package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestHasAttributeBuiltin: __builtin_has_attribute answers as gcc 13 does, for
// every attribute in every place where gcc takes it (places.txt) and for the
// assertions of the other files of testdata/hasattr. With GASTON_CHECK_GCC set
// gcc has to agree with these.
func TestHasAttributeBuiltin(t *testing.T) {
	files, err := filepath.Glob("testdata/hasattr/*.c")
	if err != nil || len(files) != 8 {
		t.Fatalf("%d files, %v", len(files), err)
	}
	places := filepath.Join(t.TempDir(), "places.c")
	if err := os.WriteFile(places, hasAttrPlaces(t), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, f := range append(files, places) {
		t.Run(filepath.Base(f), func(t *testing.T) {
			t.Parallel()
			checkAssertions(t, f)
		})
	}
}

// checkAssertions compiles the file f, in the dialect gnu2x.
func checkAssertions(t *testing.T, f string) {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.Command(driverBin(t), "-w", "-std=gnu2x", "-c", "-o", filepath.Join(dir, "a.o"), f).CombinedOutput(); err != nil {
		t.Errorf("gaston: %v\n%.2000s", err, out)
	}
	if os.Getenv("GASTON_CHECK_GCC") != "" {
		if out, err := exec.Command("gcc", "-w", "-std=gnu2x", "-c", "-o", filepath.Join(dir, "b.o"), f).CombinedOutput(); err != nil {
			t.Errorf("gcc: %v\n%.2000s", err, out)
		}
	}
}

// hasAttrPlaces makes a program of places.txt, with a declaration of its own
// for each attribute in each place.
func hasAttrPlaces(t *testing.T) []byte {
	text, err := os.ReadFile("testdata/hasattr/places.txt")
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	b.WriteString("static void cl(void *p) {}\nint tgt;\n")
	names, n := regexp.MustCompile(`\b[xsyXYQ]\b`), 0
	for _, line := range strings.Split(strings.TrimSpace(string(text)), "\n") {
		if line[0] == '#' {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 4 {
			t.Fatalf("%d fields: %s", len(f), line)
		}
		for i, not := range []string{"", "!"} {
			for _, a := range strings.Fields(f[2+i]) {
				n++
				own := func(s string) string { return names.ReplaceAllString(s, fmt.Sprintf("${0}%d", n)) }
				kind, decl, local := strings.Cut(f[0], " ")
				if !local || len(kind) != 1 {
					kind, decl = "", f[0]
				}
				a = strings.ReplaceAll(a, `"q"`, fmt.Sprintf(`"q%d"`, n))
				decl = strings.ReplaceAll(own(decl), "@", "__attribute__(("+a+"))")
				name, _, _ := strings.Cut(a, "(")
				assert := fmt.Sprintf("_Static_assert(%s__builtin_has_attribute(%s, %s), \"%s of %s\");", not, own(f[1]), name, name, f[0])
				switch kind {
				case "L":
					fmt.Fprintf(&b, "void f%d(void) { %s %s }\n", n, decl, assert)
				case "R":
					fmt.Fprintf(&b, "void f%d(%s) { %s }\n", n, decl, assert)
				default:
					fmt.Fprintf(&b, "%s\n%s\n", decl, assert)
				}
			}
		}
	}
	if n != 2550 {
		t.Errorf("%d attributes in places", n)
	}
	return b.Bytes()
}

// TestHasAttributeErrors: what is no attribute or no operand is an error, and
// so is what gaston does not answer.
func TestHasAttributeErrors(t *testing.T) {
	for _, tt := range []struct{ query, want string }{
		{"x, nosuch", "unknown attribute 'nosuch'"},
		{"nope, aligned", "undefined variable 'nope'"},
		{"x, aligned(3)", "not a positive power of 2"},
		{"x, ", "expected the name of an attribute"},
		{"x", "syntax error"},
		{"x, packed, aligned", "syntax error"},
		{"x, format(printf)", "wrong number of arguments specified for 'format' attribute"},
		{"f, malloc(f, 1)", "'malloc' with arguments is not supported"},
		{`f, no_sanitize("address")`, "'no_sanitize' with arguments is not supported"},
		{"s, warn_if_not_aligned(8)", "'warn_if_not_aligned' with arguments is not supported"},
		{"memcpy, nonnull", "not supported for the library function 'memcpy'"},
		{"__builtin_abs, const", "not supported for the library function '__builtin_abs'"},
		{"a + 1, aligned", "not supported for the value of an operator"},
		{"s.b, packed", "'b'"},
	} {
		src := "typedef int A __attribute__((aligned(16))); A a; int x, f(void); struct { int a; } s;\n" +
			"void *memcpy(void *, const void *, unsigned long);\nint g(void) { return __builtin_has_attribute(" + tt.query + "); }\n"
		file := filepath.Join(t.TempDir(), "e.c")
		if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(driverBin(t), "-c", "-o", os.DevNull, file).CombinedOutput()
		if err == nil || !strings.Contains(string(out), tt.want) {
			t.Errorf("%s: %v\n%s", tt.query, err, out)
		}
	}
}
