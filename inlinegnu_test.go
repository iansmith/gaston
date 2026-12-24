package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestInlineOverride: what may follow a definition that is "extern inline" in
// GNU C90, as gcc 13 has it: accepted or not, and the symbol of the function in
// the object. sym is what nm says of f, "" for no symbol; the unit is rejected
// if sym is "error".
func TestInlineOverride(t *testing.T) {
	if _, err := exec.LookPath("nm"); err != nil {
		t.Skip("no nm")
	}
	const use = "\nint use(void) { return f(); }\n"
	for _, tt := range []struct{ src, sym string }{
		// The attribute gnu_inline gives inline that meaning in C99 too.
		{"extern inline __attribute__((gnu_inline)) int f(void) { return 0; }\nstatic inline int f(void) { return 1; }", "c99 t"},
		{"__attribute__((gnu_inline)) extern inline int f(void) { return 0; }\nint f(void) { return 1; }", "c99 T"},
		{"extern inline __attribute__((gnu_inline)) int f(void);\nstatic inline int f(void) { return 1; }", "c99 t"},
		{"inline __attribute__((gnu_inline)) int f(void) { return 0; }\nstatic int f(void) { return 1; }", "c99 error"},
		{"extern inline __attribute__((gnu_inline)) int f(void) { return 0; }\n" +
			"extern inline __attribute__((gnu_inline)) int f(void) { return 1; }", "c99 error"},
		// A static declaration overrides it: the function is another one.
		{"extern inline int f() { return 0; }\nstatic inline int f() { return 1; }", "t"},
		{"extern inline int f() { return 0; }\nstatic int f() { return 1; }", "t"},
		{"extern int inline f () { return 0; }\nstatic int inline f () { return 1; }", "t"},
		{"extern inline int f(void) { return 0; }\nstatic inline int f(void);\nstatic inline int f(void) { return 1; }", "t"},
		{"extern inline int f(void) { return 0; }\nint user(void) { return f(); }\nstatic inline int f(void) { return 1; }", "t"},
		{"int f(void);\nextern inline int f(void) { return 0; }\nstatic int f(void) { return 1; }", "t"},
		// Without a definition after it, the function has none.
		{"extern inline int f(void) { return 0; }\nstatic int f(void);", "U"},
		// The definition for every file may follow, as before.
		{"extern inline int f(void) { return 0; }\ninline int f(void) { return 1; }", "T"},
		{"extern inline int f(void) { return 0; }\nint f(void) { return 1; }", "T"},
		{"extern inline int f(void);\nstatic inline int f(void) { return 1; }", "t"},
		// Not another "extern inline" one, and nothing after the one that overrides.
		{"extern inline int f(void) { return 0; }\nextern inline int f(void) { return 1; }", "error"},
		{"extern inline int f(void) { return 0; }\nextern inline int f(void) { return 0; }\nstatic int f(void) { return 1; }", "error"},
		{"extern inline int f(void) { return 0; }\nstatic inline int f(void) { return 1; }\nstatic inline int f(void) { return 2; }", "error"},
		{"extern inline int f(void) { return 0; }\nstatic int f(void) { return 1; }\nint f(void) { return 2; }", "error"},
		{"inline int f(void) { return 0; }\nstatic inline int f(void) { return 1; }", "error"},
		{"static inline int f(void) { return 1; }\nextern inline int f(void) { return 0; }", "error"},
		{"int f(void) { return 1; }\nextern inline int f(void) { return 0; }", "error"},
	} {
		dir := tree(t, map[string]string{"t.c": tt.src + use})
		modes := []string{"-std=gnu89", "-fgnu89-inline"}
		if sym, c99 := strings.CutPrefix(tt.sym, "c99 "); c99 {
			tt.sym, modes = sym, append(modes, "-std=gnu17", "-std=c99")
		}
		for _, opts := range modes {
			for _, cc := range cppCompilers(t) {
				got := "error"
				if r := runIn(t, dir, cc, opts, "-w", "-c", "-o", "t.o", "t.c"); r.status == 0 {
					got = ""
					for _, line := range strings.Split(runIn(t, dir, "nm", "t.o").stdout, "\n") {
						if f := strings.Fields(line); len(f) >= 2 && strings.Contains(f[len(f)-1], overridden) {
							t.Errorf("%s %s: %q: symbol %s", filepath.Base(cc), opts, tt.src, f[len(f)-1])
						} else if len(f) >= 2 && f[len(f)-1] == "f" {
							got = f[len(f)-2]
						}
					}
				}
				if got != tt.sym {
					t.Errorf("%s %s: %q: f is %q, want %q", filepath.Base(cc), opts, tt.src, got, tt.sym)
				}
			}
		}
	}
}

// TestInlineRedefinedC99: in C99 two inline definitions of a function are a
// redefinition, and "extern inline" is the definition for every file, which
// nothing overrides.
func TestInlineRedefinedC99(t *testing.T) {
	for _, src := range []string{
		"inline int f(void) { return 0; }\ninline int f(void) { return 1; }",
		"inline int f(void) { return 0; }\nint f(void) { return 1; }",
		"inline int f(void) { return 0; }\nstatic inline int f(void) { return 1; }",
		"extern inline int f(void) { return 0; }\nstatic int f(void) { return 1; }",
		"extern inline int f(void) { return 0; }\nextern inline int f(void) { return 1; }",
	} {
		dir := tree(t, map[string]string{"t.c": src + "\n"})
		for _, cc := range cppCompilers(t) {
			if r := runIn(t, dir, cc, "-c", "-o", "/dev/null", "t.c"); r.status == 0 {
				t.Errorf("%s: %q is accepted", filepath.Base(cc), src)
			}
		}
	}
}
