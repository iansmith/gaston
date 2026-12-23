package main

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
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

// TestMacroErrorPositions: an error at a token of a macro's replacement list
// names its line in the definition, and a note the line of the macro call. A
// token of an argument has the line it is on. want lists the lines of the
// errors, each with that of its note. With GASTON_CHECK_GCC set, gcc must report
// the same lines.
func TestMacroErrorPositions(t *testing.T) {
	const macros = `#define BAD(x) \
  (x + undef1)
#define INNER(y) undef2 + (y)
#define OUTER(z) \
  \
  INNER(z)
#define P(a, b) a##b
#define PP(a) \
  ident##a
#define STR(x) \
  #x
#define OBJ undef3
#define ARG(q) q
#define MOD(q, r) \
  ((q) % \
  (r))
`
	const defs = "int f(int a) {\n"
	first := 1 + strings.Count(macros+defs, "\n") // the line of the statement
	for _, tt := range []struct {
		stmt string
		want string // L+N is line N of the statement
	}{
		{"a = BAD(\na);", "2<L+0"},
		{"a =\n BAD(\n\na);", "2<L+1"},
		{"a = OUTER(\n1);", "3<L+0"},
		{"a = ARG(\n(1 +\n undef4)\n);", "L+2"},
		{"a = ARG(ARG(\n undef4) +\n 1);", "L+1"},
		{"a = ARG(a +\n OBJ);", "12<L+1"},
		{"a = P(un,\n def4);", "L+0"},
		{"a = PP(\n7);", "9<L+0"},
		{"STR(a)\n * 2;", "L+1"},
		{"a = MOD(a,\n 1.5);", "15<L+0"},
		{"ARG(a\n = undef4\n);", "L+1"},
		{"ARG(a = 1\n);\na = undef4;", "L+2"},
		{"ARG((\na\n+ 1) =\n 4);", "L+2"},
		{"a = __LINE__ +\n __LINE__ + undef4;", "L+1"},
		{"a = BAD(1) + 1 +\n OBJ;", "2<L+0 12<L+1"},
		{"\n#line 1 \"test.c\"\na = undef4;", "1"},
	} {
		var want []string
		for _, w := range strings.Fields(tt.want) {
			w = regexp.MustCompile(`L\+\d`).ReplaceAllStringFunc(w, func(s string) string {
				return strconv.Itoa(first + int(s[2]-'0'))
			})
			line, call, isBody := strings.Cut(w, "<")
			want = append(want, "test.c:"+line+": error")
			if isBody {
				want = append(want, "test.c:"+call+": note: in expansion of macro")
			}
		}
		src := macros + defs + tt.stmt + "\nreturn a; }\n"
		pp := newPreprocessor(nil, nil)
		pp.lineMarkers = true
		text, err := pp.Preprocess(src, "test.c")
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, line := range strings.Split(compileError(t, text), "\n") {
			if m := regexp.MustCompile(`^test\.c:\d+: (note: in expansion of macro)?`).FindStringSubmatch(line); m == nil {
				got = append(got, line)
			} else if m[1] != "" {
				got = append(got, m[0])
			} else {
				got = append(got, m[0]+"error")
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s\n\tgot %q, want %q", tt.stmt, got, want)
		}
		if os.Getenv("GASTON_CHECK_GCC") != "" {
			cmd := exec.Command("gcc", "-fsyntax-only", "-x", "c", "-")
			cmd.Stdin = strings.NewReader("#line 1 \"test.c\"\n" + src)
			out, _ := cmd.CombinedOutput()
			for _, w := range want {
				re := strings.Replace(regexp.QuoteMeta(w), ": ", `:\d+: `, 1)
				if !regexp.MustCompile("(?m)^" + re).Match(out) {
					t.Errorf("%s\n\tgcc has no %q: %s", tt.stmt, w, out)
				}
			}
		}
	}
}

// TestSemanticWarningPosition: a warning names the current position and is not
// an error.
func TestSemanticWarningPosition(t *testing.T) {
	var errs []string
	st := &symTable{errs: &errs}
	outer := st.enter(srcPos{file: "test.c", line: 4}, &errs)
	st.warn("inside")
	st.leave(outer, &errs)
	st.warn("outside")
	want := []string{"test.c:4: warning: inside", "gaston: warning: outside"}
	if !slices.Equal(st.warnings, want) || len(errs) > 0 {
		t.Errorf("warnings %q, errors %q, want %q", st.warnings, errs, want)
	}
}
