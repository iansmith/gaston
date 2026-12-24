package main

import (
	"fmt"
	"strings"
	"testing"
)

// TestStrictPrototypes: -Wstrict-prototypes, which gaston did not know, tells
// of every "()" of a declaration or a type name, at the line gcc 13 gives for
// it, and of the definitions that tell no types.
func TestStrictPrototypes(t *testing.T) {
	const strict = "-Wstrict-prototypes"
	sources := []struct {
		src  string
		want string // the lines of the warnings, in gnu17
		c2x  string // and in C2X, "-" if it refuses the source
	}{
		{"int\nf\n(\n)\n;\n", "5", ""},
		{"int f(void) {\n  int x;\n  extern int\n  g\n  ();\n  return (\n   (int (*)\n   ())\n   0)();\n}\n", "5", ""},
		{"int f(void) {\n  return ((int (*)\n())f)(); }\n", "3", ""},
		{"struct s {\n int a;\n int (*p)\n ();\n int b;\n};\n", "4", ""},
		{"int g(int a,\n int (*b)\n (),\n int c);\n", "3", ""},
		{"int f(int);\nint f(a) int a; { return a; }\nint k();\nint k() { return 0; }\n", "3 4", "-"},
		{"int abs(int);\nint abs();\nint printf();\n", "2 3", "-"},
		{"int f(a) int a; { return a; }\nint g() { return 1; }\n", "1 2", "-"},
		{"int (*f())() { return 0; }\nint (*g(void))() { return 0; }\n", "1 1 2", ""},
		{"#define D int f();\nD\n#define E ()\nint g E;\n", "2 4", ""},
		{"typedef int T();\nT f;\nT *p;\nextern T g;\n", "1", ""},
		{"static inline int f() { return 0; }\nint (f)();\n", "1 2", ""},
		{"int x, f(), y;\nint (*a[2])();\n", "1 2", ""},
		{"typeof(int()) *q;\nint a[sizeof(int())];\nint b = sizeof(int (*)());\n", "1 2 3", ""},
		{"void *p; int f(void) { return ((int (*)())p)(1); }\nint g(void) { return _Generic(g, int (*)(): 1); }\n", "1 2", "-"},
		{"int g(int h());\nint k(int (*)());\nint f(int (*g)()) { return g(); }\n", "1 2 3", ""},
		{"int f(void) { return 0; }\nint f();\nint h(void) { return ({ int k(); k(); }); }\n", "2 3", ""},
		{"int f(g) int (*g)(); { return g(); }\n", "1 1", "-"},
		{"int h(void) { int (*p)() = (int (*)())0; return !p; }\nlong k(void) { return (long)(int (*)())(1 - 1); }\nint l = sizeof((int (*)())0); int (*m)(void) = (int (*)())0;\n", "1", ""},
		{"#include <h.h>\nP;\nint z E;\n#define Q(x) x\nQ(int a());\n", "2 3 5", ""},
	}
	files := map[string]string{"sys/h.h": "int f();\nint g() { return 0; }\n#define P int (*pp)()\n#define E ()\n"}
	var rows []saidRow
	said := func(lines string) (want []string) {
		for _, line := range strings.Fields(lines) {
			want = append(want, line+": "+notPrototype)
		}
		return want
	}
	for i, s := range sources {
		name := fmt.Sprintf("s%d.c", i)
		files[name] = s.src
		rows = append(rows, saidRow{name, strict + " -std=gnu17", said(s.want), false},
			saidRow{name, "-Wall -Wextra -pedantic -Wno-old-style-definition -std=gnu17", nil, false})
		if s.c2x != "-" {
			rows = append(rows, saidRow{name, strict + " -std=c2x", said(s.c2x), false})
		}
	}
	rows = append(rows,
		saidRow{"s0.c", strict + " -Werror=strict-prototypes", said("5"), true},
		saidRow{"s0.c", "-Werror=strict-prototypes", said("5"), true},
		saidRow{"s0.c", strict + " -Wno-strict-prototypes", nil, false},
		saidRow{"s0.c", strict + " -w", nil, false})
	checkSaid(t, tree(t, files), rows, "is used uninitialized", "unused", "empty declaration", "infinite", "ISO C", "defined but not used", "a parameter list without types",
		"recursive call", "conflicting types for built-in", "is declared in header", "to a function type")
}
