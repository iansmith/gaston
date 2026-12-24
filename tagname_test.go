package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestWrittenNames: a diagnostic names a tag, or an object with static
// storage, of a block as the program wrote it, not as the compiler knows it
// ("inc.1"), and a struct without a tag as gcc does. gcc refuses each of these
// too and names the same.
func TestWrittenNames(t *testing.T) {
	internal := regexp.MustCompile(`'[A-Za-z_]\w*\.\d+'|__anon_`)
	bin := driverBin(t)
	for _, tt := range []struct{ body, says, gcc string }{
		{"struct inc; struct inc v;", "undefined struct 'inc'", "'v'"},
		{"struct inc *p; p->a = 1;", "unknown struct 'inc'", "struct inc"},
		{"struct inc *p; p++;", "struct or union 'inc' is incomplete", "struct inc"},
		{"struct inc; struct inc a[2];", "undefined struct 'inc'", "incomplete"},
		{"struct inc; int n = sizeof(struct inc);", "undefined struct 'inc'", "struct inc"},
		{"struct d { int a; }; struct d { int b; };", "redefinition of struct or union 'd'", "struct d"},
		{"struct d { struct d m; };", "undefined struct 'd'", "'m'"},
		{"struct inc; struct o { struct inc m; };", "undefined struct 'inc'", "'m'"},
		{"struct d { int a; } x; x.zz = 1;", "struct 'd' has no field 'zz'", "struct d"},
		{"union u { int a; } x; x.zz = 1;", "struct 'u' has no field 'zz'", "union u"},
		{"{ struct d { int a; } x; x.zz = 1; }", "struct 'd' has no field 'zz'", "struct d"},
		{"struct { int a; } x; x.zz = 1;", "struct '<anonymous>' has no field 'zz'", "struct <anonymous>"},
		{"static int y = arg;", "global 'y': initializer must be a constant", "initializer element is not constant"},
		{"{ static int *p = &arg; }", "global 'p': initializer must be a constant", "initializer element is not constant"},
	} {
		src := "struct inc; struct d { int z; }; int y;\nvoid f(int arg) {\n" + tt.body + "\n}\n"
		dir := tree(t, map[string]string{"t.c": src})
		r := runIn(t, dir, bin, "-c", "-o", os.DevNull, "t.c")
		if r.status == 0 || !strings.Contains(r.stderr, tt.says) || internal.MatchString(r.stderr) {
			t.Errorf("%s\n\tstatus %d, want %q and no internal name:\n%s", tt.body, r.status, tt.says, r.stderr)
		}
		if !checkGcc() {
			continue
		}
		if r := runIn(t, dir, "gcc", "-c", "-o", os.DevNull, "t.c"); r.status == 0 || !strings.Contains(r.stderr, tt.gcc) {
			t.Errorf("gcc: %s\n\tstatus %d, want %q:\n%s", tt.body, r.status, tt.gcc, r.stderr)
		}
	}
	// A tag of the file, or a name with a dot that is no such name, stays.
	for _, name := range []string{"inc", "a.b", "inc.", "inc.1x", ".1"} {
		if got := writtenTag(name); got != name {
			t.Errorf("writtenTag(%q) = %q", name, got)
		}
	}
	if got := writtenTag("inc.12"); got != "inc" {
		t.Errorf("writtenTag(inc.12) = %q", got)
	}
}
