package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestSemanticErrorPositions: an error names the line of the token that gcc
// names. Each source has one error, on the line that contains "HERE". With
// GASTON_CHECK_GCC set, gcc must report an error on that line, too.
func TestSemanticErrorPositions(t *testing.T) {
	for _, tt := range []struct{ src, want string }{
		{"int g(void)\n{\n  return\n   undefd; /*HERE*/\n}", "undefined variable 'undefd'"},
		{"int f(int);\nint g(void) {\n  return f( /*HERE*/\n  1,\n  2);\n}", "'f' expects 1 args, got 2"},
		{"int f(int);\nint g(void) {\n  return f(1) + \"a\"\n  \"b\"[0] +\n  f(); /*HERE*/\n}", "'f' expects 1 args, got 0"},
		{"int g(void) {\n  const int c = 1;\n  c\n  = /*HERE*/\n  2;\n  return c;\n}", "read-only variable 'c'"},
		{"int g(void) {\n  const int c = 1;\n  /*\n\n*/ return\n  c++ /*HERE*/ ;\n}", "increment of read-only variable 'c'"},
		{"struct s { int a; } s;\nint g(void) {\n  return s.a +\n   s.b; /*HERE*/\n}", "has no field 'b'"},
		{"struct s { int a; };\nstruct s v = {\n  1,\n};\nstruct s w = {\n  .b = 1, /*HERE*/\n};", "no field 'b'"},
		{"int v;\nint a[] = {\n  1,\n  2 +\n  3,\n  v, /*HERE*/\n};", "initializer must be a constant"},
		{"int g(int x) {\n  switch (x) {\n  case 1:\n  case 2:\n    x++;\n  case 1: /*HERE*/\n    x--;\n  }\n  return x;\n}", "duplicate case value 1"},
		{"int g(int x) {\n  switch (x) {\n  default:\n  case 2:\n  default: /*HERE*/\n    x--;\n  }\n  return x;\n}", "multiple default labels"},
		{"int g(void) {\n  int x;\n  float\n    x; /*HERE*/\n  return 0;\n}", "redeclaration of 'x'"},
		{"int g(void) { return 0; }\nint\ng(void) /*HERE*/\n{ return 0; }", "redeclaration of function 'g'"},
		{"void f(int n) {\n  goto in; /*HERE*/\n  int a[n];\nin:\n  a[0] = 1;\n}", "jumps into the scope"},
		{"struct s { int a; } s;\nint g(void) {\n  int x;\n  x = 1;\n  x = s; /*HERE*/\n  return x;\n}", "cannot be converted"},
		{"struct s { int a; } s;\nint g(void) {\n  if (1)\n    while (s) /*HERE*/\n      ;\n  return 0;\n}", "not a scalar"},
	} {
		line := 1 + strings.Count(tt.src[:strings.Index(tt.src, "HERE")], "\n")
		pp := newPreprocessor(nil, nil)
		pp.lineMarkers = true
		src, err := pp.Preprocess(tt.src, "test.c")
		if err != nil {
			t.Fatal(err)
		}
		got := compileError(t, src)
		if want := fmt.Sprintf("test.c:%d: ", line); !strings.HasPrefix(got, want) || !strings.Contains(got, tt.want) || strings.Contains(got, "\n") {
			t.Errorf("%s\n\tgot %q, want %q ... %q", tt.src, got, want, tt.want)
		}
		if os.Getenv("GASTON_CHECK_GCC") != "" {
			cmd := exec.Command("gcc", "-fsyntax-only", "-x", "c", "-")
			cmd.Stdin = strings.NewReader(tt.src)
			out, _ := cmd.CombinedOutput()
			if !regexp.MustCompile(fmt.Sprintf(`<stdin>:%d:\d+: error: `, line)).Match(out) {
				t.Errorf("%s\n\tgcc has no error on line %d: %s", tt.src, line, out)
			}
		}
	}
}

// TestSemanticWarningPosition: a warning names its line and does not stop the
// compilation.
func TestSemanticWarningPosition(t *testing.T) {
	permissive = true
	defer func(old *os.File) { permissive, os.Stderr = false, old }(os.Stderr)
	f, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = f
	got := compileError(t, "int f(int);\nint g(void) {\n  return\n  f();\n}\n")
	f.Close()
	out, _ := os.ReadFile(f.Name())
	if want := "test.c:4: warning: 'f' expects 1 args, got 0\n"; got != "" || string(out) != want {
		t.Errorf("error %q, stderr %q, want %q", got, out, want)
	}
}
