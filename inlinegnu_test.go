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

// TestGNUInlineDeclarations: the attribute gnu_inline, written @, in the
// declarations of a function, as gcc 13 has it: the symbol of f in the object
// ("U" if this unit does not define it for others, "error" if it is rejected)
// in C17 and in GNU C90. The attribute says something only in a declaration
// that says inline; the inline declarations have it all or none; and one of
// them without extern makes the definition the one for every file.
func TestGNUInlineDeclarations(t *testing.T) {
	if _, err := exec.LookPath("nm"); err != nil {
		t.Skip("no nm")
	}
	for _, tt := range []struct{ src, gnu17, gnu89 string }{
		{"@ inline int f(void); extern inline @ int f(void) { return 1; }", "T", "T"},
		{"inline int f(void); extern inline @ int f(void) { return 1; }", "error", "error"},
		{"extern inline int f(void); extern inline @ int f(void) { return 1; }", "error", "error"},
		{"extern inline @ int f(void); inline @ int f(void) { return 1; }", "T", "T"},
		{"extern inline @ int f(void); extern inline @ int f(void) { return 1; }", "U", "U"},
		{"inline @ int f(void); int f(void) { return 1; }", "T", "T"},
		{"extern inline @ int f(void); int f(void) { return 1; }", "T", "T"},
		{"int f(void); extern inline @ int f(void) { return 1; }", "U", "U"},
		{"@ int f(void); extern inline @ int f(void) { return 1; }", "U", "U"},
		{"@ int f(void); extern inline int f(void) { return 1; }", "T", "U"},
		{"@ int f(void); inline int f(void) { return 1; }", "T", "T"},
		{"@ int f(void); int f(void); inline @ int f(void) { return 1; }", "T", "T"},
		{"static inline @ int f(void); static inline int f(void) { return 1; }", "error", "error"},
		{"static inline int f(void); static inline @ int f(void) { return 1; }", "error", "error"},
		{"extern inline @ int f(void); static inline int f(void) { return 1; }", "t", "t"},
		{"extern inline @ int f(void); static inline @ int f(void) { return 1; }", "t", "t"},
		{"extern inline @ int f(void) {return 1;} static inline int f(void) { return 2; }", "t", "t"},
		{"extern inline @ int f(void) {return 1;} int f(void) { return 2; }", "T", "T"},
		{"extern inline @ int f(void) {return 1;} inline @ int f(void);", "T", "T"},
		{"extern inline @ int f(void) {return 1;} int f(void);", "U", "U"},
		{"extern inline int f(void) {return 1;} inline int f(void);", "T", "T"},
		{"[[gnu::gnu_inline]] extern inline int f(void); [[gnu::gnu_inline]] inline int f(void) { return 1; }", "T", "T"},
		{"[[gnu::gnu_inline]] extern inline int f(void) { return 1; }", "U", "U"},
		{"extern inline @ int f(void) {return 1;} __typeof__(f) f; ", "U", "U"},
		{"int f(void) @; extern inline int f(void) { return 1; }", "T", "U"},
		{"extern inline int f(void) @; extern inline @ int f(void) { return 1; }", "U", "U"},
		{"@ int f(void) { return 1; }", "T", "T"},
		{"extern @ int f(void) { return 1; }", "T", "T"},
		{"static @ int f(void) { return 1; }", "t", "t"},
		{"inline @ int f(void) { return 1; }", "T", "T"},
		{"extern inline @ int f(void) { return 1; }", "U", "U"},
		{"static inline @ int f(void) { return 1; }", "t", "t"},
		{"@ inline int f(void); int f(void) { return 1; }", "T", "T"},
		{"inline int f(void); @ int f(void) { return 1; }", "T", "T"},
		{"extern inline int f(void); @ int f(void) { return 1; }", "T", "T"},
		{"extern inline @ int f(void); extern inline int f(void) { return 1; }", "error", "error"},
		{"extern inline @ int f(void) { return 1; } int f(void) { return 2; }", "T", "T"},
		{"extern inline @ int f(void) { return 1; } int f(void);", "U", "U"},
		{"@ int f(void); int f(void) { return 1; }", "T", "T"},
		{"inline int f(void) @; int f(void) { return 1; }", "T", "T"},
		{"int f(void) @; inline int f(void) @; inline int f(void) { return 1; }", "error", "error"},
		{"inline int f(void); int f(void) @; inline int f(void) { return 1; }", "T", "T"},
	} {
		src := strings.ReplaceAll(tt.src, "@", "__attribute__((gnu_inline))") + "\nint use(void) { return f(); }\n"
		dir := tree(t, map[string]string{"t.c": src})
		for std, want := range map[string]string{"-std=gnu17": tt.gnu17, "-std=gnu89": tt.gnu89} {
			for _, cc := range cppCompilers(t) {
				got := "error"
				if r := runIn(t, dir, cc, std, "-w", "-c", "-o", "t.o", "t.c"); r.status == 0 {
					got = ""
					for _, line := range strings.Split(runIn(t, dir, "nm", "t.o").stdout, "\n") {
						f := strings.Fields(line)
						if len(f) >= 2 && f[len(f)-1] == "f" {
							got = f[len(f)-2]
						} else if len(f) >= 2 && f[len(f)-1] == "f.inline" && got == "" {
							got = "U" // the copy that the calls of this file run
						}
					}
				}
				if got != want {
					t.Errorf("%s %s: %q: f is %q, want %q", filepath.Base(cc), std, tt.src, got, want)
				}
			}
		}
	}
}

// TestGNUInlineIgnored: gcc's warning about the attribute on a declaration that
// does not say inline.
func TestGNUInlineIgnored(t *testing.T) {
	for src, warns := range map[string]bool{
		"__attribute__((gnu_inline)) int f(void) { return 1; }":               true,
		"static __attribute__((gnu_inline)) int f(void);":                     true,
		"int f(void) __attribute__((gnu_inline));":                            true,
		"__attribute__((gnu_inline)) int v;":                                  true,
		"extern inline __attribute__((gnu_inline)) int f(void) { return 1; }": false,
		"static inline __attribute__((gnu_inline)) int f(void) { return 1; }": false,
	} {
		dir := tree(t, map[string]string{"t.c": src + "\n"})
		for _, cc := range cppCompilers(t) {
			r := runIn(t, dir, cc, "-c", "-o", "t.o", "t.c")
			got := strings.Contains(strings.NewReplacer("\u2018", "'", "\u2019", "'").Replace(r.stderr), "warning: 'gnu_inline' attribute ignored")
			if r.status != 0 || got != warns {
				t.Errorf("%s: %q: status %d, warning %v, want %v: %s", filepath.Base(cc), src, r.status, got, warns, r.stderr)
			}
		}
	}
}
