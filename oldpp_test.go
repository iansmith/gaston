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

// TestMacroRedefinition: a #define that changes a macro, and the macros that
// are the preprocessor's own. gcc 13 takes the new definition with a warning
// in every mode and rejects it with -pedantic-errors; the #undef of one of
// its own is a warning with -pedantic-errors too.
func TestMacroRedefinition(t *testing.T) {
	checkOldC(t, []oldCCase{
		{"#define A 1\n#define A 2\nint x[A];", "wwwEE", `"A" redefined`},
		{"#define A 1+2\n#define A 1 + 2\nint x;", "wwwEE", `"A" redefined`},
		{"#define A (1)\n#define A ( 1 )\nint x;", "wwwEE", `"A" redefined`},
		{"#define A a ## b\n#define A a##b\nint x;", "wwwEE", `"A" redefined`},
		{"#define A a ## b\n#define A a## b\nint x;", "wwwEE", `"A" redefined`},
		{"#define A\n#define A 1\nint x;", "wwwEE", `"A" redefined`},
		{"#define A \"a\" \"b\"\n#define A \"a\"\"b\"\nint x;", "wwwEE", `"A" redefined`},
		{"#define F(x) x\n#define F(y) y\nint x;", "wwwEE", `"F" redefined`},
		{"#define F(x) x\n#define F 1\nint x;", "wwwEE", `"F" redefined`},
		{"#define F(x, y) x\n#define F(x, ...) x\nint x;", "wwwEE", `"F" redefined`},
		{"#define F(x, ...) x\n#define F(x, a...) x\nint x;", "wwwEE", `"F" redefined`},
		{"#define F(x) #x\n#define F(x) # x\nint x;", "wwwEE", `"F" redefined`},
		{"#define A 1\n#define A 2\n#define A 3\nint x;", "wwwEE", `"A" redefined`},
		// the same definition again: only the amount of white space differs
		{"#define A 1 +  2\n#define A 1 + 2 /* c */\n#define A 1 /* c */ + 2\nint x;", ".....", ""},
		{"#define F(x,y) x\n#define F( x, y ) x\n#define F(x, y)  x\nint x;", ".....", ""},
		{"#define A\n#define A\n#define A /* nothing */\nint x;", ".....", ""},
		{"#define A 1\n#undef A\n#define A 2\nint x;", ".....", ""},
		// the macros that the preprocessor computes
		{"#define __FILE__ \"x.c\"\nint x;", "wwwEE", `"__FILE__" redefined`},
		{"#define __TIME__ \"now\"\nint x;", "wwwEE", `"__TIME__" redefined`},
		{"#undef __FILE__\nint x;", "wwwww", `undefining "__FILE__"`},
		{"#undef __DATE__\n#define __DATE__ \"today\"\nint x;", "wwwww", `undefining "__DATE__"`},
		{"#define __FILE__ \"x.c\"\n#undef __FILE__\n#undef __FILE__\nint x;", "wwwEE", `"__FILE__" redefined`},
		// the names that gcc guards: any definition counts, and #undef
		{"#define __STDC__ 1\nint x;", "wwwEE", `"__STDC__" redefined`},
		{"#define __LINE__ 5\nint x;", "wwwEE", `"__LINE__" redefined`},
		{"#define __COUNTER__ 5\nint x;", "wwwEE", `"__COUNTER__" redefined`},
		{"#define __has_include(x) 0\nint x;", "wwwEE", `"__has_include" redefined`},
		{"#undef __LINE__\n#undef __LINE__\nint x;", "wwwww", `undefining "__LINE__"`},
		{"#undef __STDC_VERSION__\nint x;", "ww.w.", `undefining "__STDC_VERSION__"`}, // C90 has none
		{"#undef __has_include\nint x;", "wwwww", `undefining "__has_include"`},
		// the target's macros are ordinary ones
		{"#define __aarch64__ 1\n#undef __aarch64__\n#undef __linux__\nint x;", ".....", ""},
		{"#define __aarch64__ 2\nint x;", "wwwEE", `"__aarch64__" redefined`},
		// nothing in a group that is skipped
		{"#define A 1\n#if 0\n#define A 2\n#undef __FILE__\n#endif\nint x;", ".....", ""},
	})
	// The last definition is the macro, and each line is reported once.
	got, diags := ppFiles(t, map[string]string{
		"a.c": "#define A 1\n#define A 2\nA\n#define F(x) x\n#define F(x) x x\nF(a)\n#define __FILE__ \"f\"\n__FILE__\n#undef __LINE__\n__LINE__\n" +
			"#undef __LINE__\n#undef __FILE__\n#include \"b.h\"\nA\n",
		"b.h": "#define A 3\n",
	})
	want := "a.c:2: warning: \"A\" redefined\na.c:5: warning: \"F\" redefined\na.c:7: warning: \"__FILE__\" redefined\n" +
		"a.c:9: warning: undefining \"__LINE__\"\nb.h:1: warning: \"A\" redefined\n"
	if got != `2 a a "f" __LINE__ 3` || diags != want {
		t.Errorf("got %q and\n%swant\n%s", got, diags, want)
	}
}

// TestBackslashAtEnd: a file whose last line ends in a backslash. gcc 13 drops
// the backslash with a warning in every mode, an error with -pedantic-errors;
// without a newline after it the backslash is a character of the program.
func TestBackslashAtEnd(t *testing.T) {
	const msg = "backslash-newline at end of file"
	checkOldC(t, []oldCCase{ // each gets a newline at its end
		{"int x;\n\\", "wwwEE", msg},
		{"int x; \\", "wwwEE", msg},
		{"int x;\n#define A 1 \\", "wwwEE", msg},
		{"int x; /* c */ \\", "wwwEE", msg},
		{"int x;\n\\\n\\", "wwwEE", msg},
		{"int x = 1 + \\\n2;", ".....", ""},
		{"#define A 1 \\\n + 2\nint x = A;", ".....", ""},
	})
	bin := driverBin(t)
	dir := tree(t, map[string]string{
		"nl.c":      "int x;\n\\\n",
		"crlf.c":    "int x;\r\n\\\r\n",
		"lines.c":   "int a = 1 + \\\n 2;\n#define M 3 \\\n  + 4\nint b = M;\n\\\n\\\n\\\n",
		"comment.c": "int x; // to the end \\\n", // gaston did not come back from this one
		"inc.c":     "#include \"nl.c\"\nint y;\n",
		"none.c":    "int x;\n\\",
		"plain.c":   "int x;",
	})
	for _, tt := range []struct{ file, at, opts string }{
		{"nl.c", "nl.c:2:", ""}, {"crlf.c", "crlf.c:2:", ""}, {"lines.c", "lines.c:6:", ""},
		{"comment.c", "comment.c:1:", ""}, {"inc.c", "nl.c:2:", ""},
		{"nl.c", "nl.c:2:", "-pedantic-errors"}, {"nl.c", "nl.c:2:", "-Werror"}, {"nl.c", "", "-w"},
		{"none.c", "", ""}, {"plain.c", "", ""},
	} {
		args := append(strings.Fields(tt.opts), "-c", "-o", os.DevNull, tt.file)
		got := runIn(t, dir, bin, args...)
		wantOK := tt.file != "none.c" && tt.opts != "-pedantic-errors" && tt.opts != "-Werror"
		said := strings.Contains(got.stderr, msg)
		if (got.status == 0) != wantOK || said != (tt.at != "") || !strings.Contains(got.stderr, tt.at) {
			t.Errorf("%s %s: status %d, want ok %v and the message at %q:\n%s", tt.file, tt.opts, got.status, wantOK, tt.at, got.stderr)
		}
		if checkGcc() {
			gcc := runIn(t, dir, "gcc", args...)
			if (gcc.status == 0) != wantOK || strings.Contains(gcc.stderr, msg) != said || !strings.Contains(gcc.stderr, tt.at) {
				t.Errorf("%s %s: gcc has status %d and\n%s", tt.file, tt.opts, gcc.status, gcc.stderr)
			}
		}
	}
}

// TestIdent: #ident and #sccs, the version strings of old sources. gcc 13
// takes them silently, says that they are an extension when it is pedantic,
// and wants one string literal.
func TestIdent(t *testing.T) {
	checkOldC(t, []oldCCase{
		{"#ident \"v1\"\nint x;", "...EE", "#ident is a GCC extension"},
		{"#sccs \"@(#)a.c 1.2\"\nint x;", "...EE", "#sccs is a GCC extension"},
		{"#define V \"v2\"\n#ident V\nint x;", "...EE", "#ident is a GCC extension"},
		{"#ident \"v1\" junk\nint x;", "wwwEE", "extra tokens at end of #ident directive"},
		{"#ident \"a\" \"b\"\nint x;", "wwwEE", "extra tokens at end of #ident directive"},
		{"#ident v1\nint x;", "EEEEE", "invalid #ident directive"},
		{"#ident\nint x;", "EEEEE", "invalid #ident directive"},
		{"#sccs 'a'\nint x;", "EEEEE", "invalid #sccs directive"},
		{"#ident L\"w\"\nint x;", "EEEEE", "invalid #ident directive"},
		{"#ident <a.c>\nint x;", "EEEEE", "invalid #ident directive"},
		{"#if 0\n#ident junk\n#sccs\n#endif\nint x;", ".....", ""},
	})
}

// systemHeaderText is a header with what the preprocessor reports in a
// program's own files.
const systemHeaderText = "#ifdef A junk\n#else junk\n#endif junk\n#undef A junk\n#define B 1\n#define B 2\n#define __FILE__ \"s\"\n#undef __LINE__\n"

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
