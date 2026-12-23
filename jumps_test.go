package main

import (
	"os"
	"strings"
	"testing"
)

// TestJumpErrors: want is the error in the body of a function, "" for valid
// code. With GASTON_CHECK_GCC set, gcc must agree on which bodies are errors.
func TestJumpErrors(t *testing.T) {
	for _, tt := range []struct{ body, want string }{
		{"break;", "break statement not within loop or switch"},
		{"if (x) { break; }", "break statement not within loop or switch"},
		{"while (x) ; break;", "break statement not within loop or switch"},
		{"continue;", "continue statement not within a loop"},
		{"switch (x) { case 1: continue; }", "continue statement not within a loop"},
		{"while (x) break; do break; while (x); for (;;) break; switch (x) { default: break; }", ""},
		{"while (x) switch (x) { case 1: continue; default: break; }", ""},
		{"for (;;) { ({ if (x) break; 1; }); continue; }", ""},
		{"case 1: ;", "label not within a switch"},
		{"default: ;", "label not within a switch"},
		{"switch (x) { while (x) { case 1: ; } }", ""},
		{"goto l;", "label 'l' is not defined"},
		{"void *p = &&l; (void)p;", "label 'l' is not defined"},
		{"void *p[] = {&&l}; l: goto *p[0];", ""},
		{"static void *p = &&l;", "label 'l' is not defined"},
		{"static void *p[] = {&&l, &&l + 4}; l: goto *p[0];", ""},
		{"static int p = (int)(long)&&l; l: ;", "initializer must be a constant"},
		{"goto l; { l: ; }", ""},
		{"l: ; l: ;", "duplicate label 'l'"},
	} {
		src := "void f(int x) {\n" + tt.body + "\n}\n"
		if got := compileError(t, src); (tt.want == "") != (got == "") || !strings.Contains(got, tt.want) ||
			got != "" && !strings.HasPrefix(got, "test.c:2: ") {
			t.Errorf("%s\n\tgot %q, want %q", tt.body, got, tt.want)
		}
		if os.Getenv("GASTON_CHECK_GCC") != "" {
			checkGCCAccepts(t, src, tt.body, tt.want == "")
		}
	}
}
