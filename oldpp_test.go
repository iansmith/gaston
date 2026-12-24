package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The tests of oldpp.go, in the manner of oldc_test.go: what gcc 13 does is in
// the tables, and GASTON_CHECK_GCC=1 asks gcc again.

// TestExtraTokens: tokens after what #ifdef, #ifndef, #undef, #include and
// #line take. gcc 13 ignores them with a warning in every mode and rejects
// them with -pedantic-errors.
func TestExtraTokens(t *testing.T) {
	msg := func(dir string) string { return "extra tokens at end of #" + dir + " directive" }
	checkOldC(t, []oldCCase{
		{"#define A 1\n#ifdef A junk\n#endif\nint x;", "wwwEE", msg("ifdef")},
		{"#ifdef A || B\n#endif\nint x;", "wwwEE", msg("ifdef")},
		{"#ifndef A junk\n#endif\nint x;", "wwwEE", msg("ifndef")},
		{"#define A 1\n#undef A junk\nint x;", "wwwEE", msg("undef")},
		{"#undef A B\nint x;", "wwwEE", msg("undef")},
		{"#include <stddef.h> junk\nint x;", "wwwEE", msg("include")},
		{"#include <stddef.h> <stdarg.h>\nint x;", "wwwEE", msg("include")},
		{"#define H <stddef.h> junk\n#include H\nint x;", "wwwEE", msg("include")},
		{"#line 5 \"f.c\" junk\nint x;", "wwwEE", msg("line")},
		{"#line 5 \"f.c\" 1\nint x;", "wwwEE", msg("line")},
		// the macros after #ifdef and #undef are not expanded
		{"#define E\n#ifdef A E\n#endif\nint x;", "wwwEE", msg("ifdef")},
		{"#define E\n#undef A E\nint x;", "wwwEE", msg("undef")},
		// nothing extra: comments, a macro that expands to nothing where gcc
		// expands, a group that is skipped
		{"#ifdef A /* a */ /* b */\n#endif\n#undef A /* a */\nint x;", ".....", ""},
		{"#include <stddef.h> /* for size_t */\n#line 5 \"f.c\" /* here */\nint x;", ".....", ""},
		{"#define E\n#include <stddef.h> E E\n#line 5 \"f.c\" E\nint x;", ".....", ""},
		{"#if 0\n#ifdef A junk\n#endif\n#undef A junk\n#include <no.h> junk\n#line 5 \"f.c\" junk\n#endif\nint x;", ".....", ""},
		// after #if the tokens are part of the expression
		{"#if 1 junk\n#endif\nint x;", "EEEEE", ""},
	})
	// The tokens are ignored: the directives do what they do without them.
	got, diags := ppFiles(t, map[string]string{
		"a.c": "#define A 1\n#ifdef A junk\na\n#endif\n#ifndef A junk\nb\n#endif\n#undef A junk\nA\n#include \"b.h\" junk\n#line 30 \"c.c\" junk\n__LINE__ __FILE__\n",
		"b.h": "h\n",
	})
	want := "a.c:2: warning: " + msg("ifdef") + "\na.c:5: warning: " + msg("ifndef") + "\na.c:8: warning: " + msg("undef") +
		"\na.c:10: warning: " + msg("include") + "\na.c:11: warning: " + msg("line") + "\n"
	if got != `a A h 30 "c.c"` || diags != want {
		t.Errorf("got %q and\n%swant\n%s", got, diags, want)
	}
}

// systemHeaderText is a header with what the preprocessor reports in a
// program's own files.
const systemHeaderText = "#ifdef A junk\n#else junk\n#endif junk\n#undef A junk\n"

// TestSystemHeaderDirectives: none of it is reported in a system header, as
// with gcc, whatever the options; in the same header found with -I it is.
func TestSystemHeaderDirectives(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{"sys/s.h": systemHeaderText, "a.c": "#include <s.h>\nint x;\n"})
	for _, tt := range []struct {
		opts       string
		ok, silent bool
	}{
		{"-isystem sys", true, true},
		{"-isystem sys -pedantic-errors", true, true},
		{"-isystem sys -Werror", true, true},
		{"-I sys", true, false},
		{"-I sys -pedantic-errors", false, false},
		{"-I sys -Werror", false, false},
	} {
		args := append(strings.Fields(tt.opts), "-c", "-o", os.DevNull, "a.c")
		for _, cc := range []string{bin, "gcc"} {
			if cc == "gcc" && !checkGcc() {
				continue
			}
			got := runIn(t, dir, cc, args...)
			said := strings.Contains(got.stderr, "s.h:")
			if (got.status == 0) != tt.ok || said == tt.silent {
				t.Errorf("%s %s: status %d, want ok %v and silent %v:\n%s", filepath.Base(cc), tt.opts, got.status, tt.ok, tt.silent, got.stderr)
			}
		}
	}
}
