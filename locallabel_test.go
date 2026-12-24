package main

import (
	"strings"
	"testing"
)

// TestLocalLabels: "__label__ a;" declares a label of its block. The verdicts
// are those of gcc 13 on this host, whose words for a label that is not
// defined are "label 'a' used but not defined" and for a declaration that is
// not at the start of its block "expected expression before '__label__'".
func TestLocalLabels(t *testing.T) {
	for _, tt := range []struct{ body, err string }{
		{"__label__ a; a: if (x++ < 3) goto a; return x;", ""},
		{"__label__ a, b; goto b; a: return 1; b: goto a;", ""},
		{"__label__ a; __label__ b; goto b; a: return 1; b: goto a;", ""},
		{"{ __label__ a; a: x++; if (x < 3) goto a; } { __label__ a; goto a; a: x += 10; } return x;", ""},
		{"a: x++; { __label__ a; if (x < 5) goto a; a: x += 100; } if (x < 200) goto a; return x;", ""},
		{"({ __label__ a; a: x++; if (x != 3) goto a; }); return x;", ""},
		{"__label__ a; return x;", ""}, // declared and not used
		{"__label__ a; int a = 1; a: return x + a;", ""},
		// defined in a block inside the one that declares it
		{"__label__ a; { a: x++; } if (x < 3) goto a; return x;", ""},
		{"__label__ a; { goto a; } a: return x;", ""},
		{"{ __label__ a; { { goto a; } } a: x++; } return x;", ""},
		{"__label__ a; goto a; { a: return x; }", ""},
		{"__label__ a; { __label__ a; goto a; a: x++; } goto a; a: return x;", ""},
		{"__label__ a; a: x++; { __label__ b; b: x++; if (x < 4) goto a; if (x < 6) goto b; } return x;", ""},
		{"__label__ a; void *p = &&a; goto *p; a: return x;", ""},
		{"void *p; { __label__ a; p = &&a; a: x++; } return x;", ""},
		{"for (;;) { __label__ out; if (x) goto out; x++; out: break; } return x;", ""},
		{"switch (x) { __label__ a; case 1: goto a; a: return 5; } return 0;", ""},
		{"if (x) { __label__ a; goto a; a:; } else { __label__ a; goto a; a:; } return 0;", ""},

		// the label of a block is not the label of that name outside it
		{"__label__ a; goto a; return x;", "label 'a' is not defined"},
		{"{ __label__ a; goto a; } a: return x;", "label 'a' is not defined"},
		{"{ __label__ a; a: x++; } goto a; return x;", "label 'a' is not defined"},
		{"{ __label__ a; a: x++; } return *(int *)&&a;", "label 'a' is not defined"},
		{"__label__ a; a: x++; a: return x;", "duplicate label 'a'"},
		{"a: x++; { __label__ a; a: x++; a: x++; } return x;", "duplicate label 'a'"},
		{"__label__ a, a; a: return x;", "duplicate label declaration 'a'"},
		{"__label__ a; __label__ a; a: return x;", "duplicate label declaration 'a'"},
		// only at the start of a block
		{"x++; __label__ a; a: return x;", "syntax error"},
		{"int y; __label__ a; a: return x;", "syntax error"},
		{"__extension__ __label__ a; a: return x;", "syntax error"},
		{"__label__; return x;", "syntax error"},
		{"__label__ 1; return x;", "syntax error"},
		{"} __label__ a; int g(void) { return 0;", "syntax error"},
		// a jump into a statement expression stays one
		{"goto a; ({ __label__ b; a: x++; b: x++; }); return x;", "goto 'a' jumps into a statement expression"},
	} {
		got := compileError(t, "int f(int x) {\n"+tt.body+"\n}\n")
		if tt.err == "" && got != "" || !strings.Contains(got, tt.err) {
			t.Errorf("%s\n\tgot %q, want %q", tt.body, got, tt.err)
		}
	}
}

// TestLocalLabelOptions: a label declaration is a GNU extension, which
// -pedantic reports once for each block that has some, at the last of them,
// and -pedantic-errors rejects.
// With GASTON_CHECK_GCC gcc must agree on whether each compiles and warns.
func TestLocalLabelOptions(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{
		"label.c": "int f(int x) {\n__label__ a, b;\n__label__ c;\n\ngoto b; a: return x; b: goto c; c: goto a; }\n" +
			"int g(int x) { { __label__ a; goto a; a: x++; } { __label__ b; __label__ c; goto b; b: goto c; c: x++; } return x; }\n",
		"ext.c": "int f(int x) { return __extension__ ({ __label__ a; goto a; a: x; }); }\n",
	})
	for _, tt := range []struct {
		file, opts string
		fails      bool
		warnings   int
	}{
		{"label.c", "", false, 0}, {"label.c", "-std=c99", false, 0}, {"label.c", "-Wall -Wextra -Werror", false, 0},
		{"label.c", "-pedantic", false, 3}, {"label.c", "-std=c11 -pedantic", false, 3}, {"label.c", "-pedantic -Wno-pedantic", false, 0},
		{"label.c", "-pedantic-errors", true, 0}, {"label.c", "-Wpedantic -Werror", true, 0}, {"label.c", "-pedantic-errors -w", false, 0},
		{"ext.c", "-pedantic-errors", false, 0}, {"ext.c", "-pedantic", false, 0},
	} {
		args := append(strings.Fields(tt.opts), "-c", "-o", "/dev/null", tt.file)
		got := runIn(t, dir, bin, args...)
		if tt.warnings > 0 && !strings.Contains(got.stderr, "label.c:3: warning: ISO C forbids") {
			t.Errorf("%s %q: no warning on line 3, where the last declaration of the first block is\n%s", tt.file, tt.opts, got.stderr)
		}
		if n := strings.Count(got.stderr, "warning: ISO C forbids label declarations"); (got.status != 0) != tt.fails || n != tt.warnings {
			t.Errorf("%s %q: status %d, %d warnings, want failure %v, %d warnings\n%s", tt.file, tt.opts, got.status, n, tt.fails, tt.warnings, got.stderr)
		}
		if checkGcc() {
			gcc := runIn(t, dir, "gcc", args...)
			if n := strings.Count(gcc.stderr, "warning: ISO C forbids label declarations"); (gcc.status != 0) != tt.fails || n != tt.warnings {
				t.Errorf("%s %q: gcc: status %d, %d warnings, want failure %v, %d warnings\n%s", tt.file, tt.opts, gcc.status, n, tt.fails, tt.warnings, gcc.stderr)
			}
		}
	}
}
