package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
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

// TestAssertions: #assert, #unassert and the test of an assertion in a #if.
// gcc 13 calls them deprecated, and an extension when it is pedantic; the
// test in a #elif it passes over in silence.
func TestAssertions(t *testing.T) {
	checkOldC(t, []oldCCase{
		{"#assert a(b)\nint x;", "wwwEE", "#assert is a deprecated GCC extension"},
		{"#unassert a(b)\nint x;", "wwwEE", "#unassert is a deprecated GCC extension"},
		{"#unassert a\nint x;", "wwwEE", "#unassert is a deprecated GCC extension"},
		{"#if #a(b)\n#endif\nint x;", "wwwEE", "assertions are a deprecated extension"},
		{"#if #a\n#endif\nint x;", "wwwEE", "assertions are a deprecated extension"},
		{"#if 0\n#elif #a(b)\n#endif\nint x;", ".....", ""},
		{"#if 0\n#assert a\n#unassert 3\n#if #a(\n#endif\n#endif\nint x;", ".....", ""},
		{"#if 0 && #a(b)\n#endif\nint x;", "wwwEE", "assertions are a deprecated extension"},
		// what the answers are
		{"#if !#system(linux) || !#system(unix) || !#system(posix) || #cpu || #machine\n#error no\n#endif\nint x;", "wwwEE", "assertions are"},
		{"#assert a(b c)\n#if !#a(b   c) || #a(bc) || #a(b) || !#a( b c )\n#error no\n#endif\nint x;", "wwwEE", "#assert is"},
		{"#assert a(b +c)\n#if #a(b+c) || #a(b + c)\n#error no\n#endif\nint x;", "wwwEE", "#assert is"},
		{"#define b c\n#define a d\n#assert a(b)\n#if #a(c) || #d(b) || !#a(b)\n#error no\n#endif\nint x;", "wwwEE", "#assert is"},
		{"#assert a(b)\n#assert a(c)\n#unassert a(b)\n#if #a(b) || !#a(c)\n#error no\n#endif\nint x;", "wwwEE", "#assert is"},
		{"#assert a(b)\n#assert a(c)\n#unassert a\n#if #a(b) || #a(c) || #a\n#error no\n#endif\nint x;", "wwwEE", "#assert is"},
		{"#assert a(b)\n#if defined a || a\n#error no\n#endif\n#ifdef a\n#error no\n#endif\nint x;", "wwwEE", "#assert is"},
		// what is wrong with one; gaston names the #if in front of an error in it
		{"#assert\nint x;", "EEEEE", "assertion without predicate"},
		{"#unassert\nint x;", "EEEEE", "assertion without predicate"},
		{"#assert 3(b)\nint x;", "EEEEE", "predicate must be an identifier"},
		{"#assert a\nint x;", "EEEEE", "missing '(' after predicate"},
		{"#unassert a junk\nint x;", "EEEEE", "missing '(' after predicate"},
		{"#assert a(\nint x;", "EEEEE", "missing ')' to complete answer"},
		{"#assert a()\nint x;", "EEEEE", "predicate's answer is empty"},
		{"#if #\n#endif\nint x;", "EEEEE", "assertion without predicate"},
		{"#if #3\n#endif\nint x;", "EEEEE", "predicate must be an identifier"},
		{"#if #a(b\n#endif\nint x;", "EEEEE", "missing ')' to complete answer"},
		{"#if #a()\n#endif\nint x;", "EEEEE", "predicate's answer is empty"},
		{"#if #a b\n#endif\nint x;", "EEEEE", "missing binary operator before token \"b\""},
	})
	// The warnings that are not the first of their translation unit.
	for _, tt := range []struct{ src, want string }{
		{"#assert a(b) junk\nint x;", "extra tokens at end of #assert directive"},
		{"#unassert a(b) junk\nint x;", "extra tokens at end of #unassert directive"},
		{"#assert a(b(c))\nint x;", "extra tokens at end of #assert directive"},
		{"#assert a(b)\n#assert a(b)\nint x;", `"a" re-asserted`},
		{"#assert system(linux)\nint x;", `"system" re-asserted`},
	} {
		if v, diags := oldCVerdict(t, tt.src, nil); v != 'w' || !strings.Contains(diags, "warning: "+tt.want) {
			t.Errorf("%s\n\tgot %c %s, want a warning: %s", tt.src, v, diags, tt.want)
		}
		if !checkGcc() {
			continue
		}
		cmd := exec.Command("gcc", "-c", "-x", "c", "-o", os.DevNull, "-")
		cmd.Stdin, cmd.Env = strings.NewReader(tt.src+"\n"), append(os.Environ(), "LC_ALL=C")
		if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "warning: "+tt.want) {
			t.Errorf("%s\n\tgcc has %v %s, the test wants a warning: %s", tt.src, err, out, tt.want)
		}
	}
}

// trigraphsIn lists the trigraphs that the diagnostics name, each as its line,
// the trigraph, and "i" for ignored or "c" for converted.
func trigraphsIn(diags string) string {
	re := regexp.MustCompile(`:(\d+):.* trigraph (\?\?.) (i|c)`)
	var found []string
	for _, m := range re.FindAllStringSubmatch(diags, -1) {
		found = append(found, m[1]+m[2]+m[3])
	}
	return strings.Join(found, " ")
}

// TestTrigraphs: gcc 13 replaces trigraphs in ISO C and with -trigraphs. It
// warns of each one that it leaves alone, and with -Wtrigraphs or -Wall of
// each one that it replaces; in a comment only of a ??/ that ends its line.
func TestTrigraphs(t *testing.T) {
	bin := driverBin(t)
	const (
		// two bytes if the trigraph was replaced, four if not
		replaced = "typedef char t[sizeof \"??=\" == 2 ? 1 : -1];\n"
		ignored  = "typedef char t[sizeof \"??=\" == 4 ? 1 : -1];\n"
		inCode   = "char a[] = \"??( ??/??/ ??? ??x\"; // ??)\nchar *b = \"??'\";\n#if 0\n??< /* ??> */ don't ??-\n#endif\n"
		// If ??/ is a backslash the first comment ends with the / of line 2,
		// and the one of line 3 goes on to the end.
		inComment = "/* ??= ??/ ??( *??/\n/ int x; /* ??! */\n// ??/  \nint y; /\\\n* ??- */\n"
	)
	dir := tree(t, map[string]string{"replaced.c": replaced, "ignored.c": ignored, "code.c": inCode, "comment.c": inComment})
	for _, tt := range []struct {
		file, options string
		status        int
		want          string
	}{
		// where they are replaced
		{"ignored.c", "", 0, "1??=i"},
		{"replaced.c", "-w", 1, ""},
		{"replaced.c", "-trigraphs", 0, ""},
		{"ignored.c", "-trigraphs", 1, ""},
		{"replaced.c", "-std=c99", 0, ""},
		{"replaced.c", "-ansi", 0, ""},
		{"replaced.c", "-std=c11 -pedantic-errors", 0, ""},
		{"ignored.c", "-std=gnu89 -pedantic-errors", 0, "1??=i"},
		{"replaced.c", "-std=gnu99 -trigraphs", 0, ""},
		{"replaced.c", "-Wp,-trigraphs", 0, ""},
		// when gcc says so
		{"ignored.c", "-Wno-trigraphs", 0, ""},
		{"ignored.c", "-Wall -Wno-trigraphs", 0, ""},
		{"ignored.c", "-Wno-trigraphs -Wall", 0, ""},
		{"ignored.c", "-Werror=trigraphs", 1, "1??=i"},
		{"ignored.c", "-Werror -Wno-error=trigraphs", 0, "1??=i"},
		{"replaced.c", "-trigraphs -Wtrigraphs", 0, "1??=c"},
		{"replaced.c", "-trigraphs -Wall", 0, "1??=c"},
		{"replaced.c", "-std=c99 -Wall", 0, "1??=c"},
		{"replaced.c", "-std=c99 -Wextra", 0, ""},
		{"replaced.c", "-std=c99 -Wall -Wno-trigraphs", 0, ""},
		{"replaced.c", "-std=c99 -Werror=trigraphs", 1, "1??=c"},
		// which ones
		{"code.c", "", 0, "1??(i 1??/i 1??/i 2??'i 4??<i 4??-i"},
		{"code.c", "-Wtrigraphs -trigraphs", 0, "1??(c 1??/c 1??/c 2??'c 4??<c 4??-c"},
		{"comment.c", "", 0, "1??/i 3??/i"},
		{"comment.c", "-std=c99 -Wtrigraphs", 0, "1??/c 3??/c"},
	} {
		args := append(strings.Fields(tt.options), "-c", "-o", os.DevNull, tt.file)
		r := runIn(t, dir, bin, args...)
		if got := trigraphsIn(r.stderr); got != tt.want || r.status != tt.status {
			t.Errorf("%s %s: got %q and status %d, want %q and status %d\n%s", tt.file, tt.options, got, r.status, tt.want, tt.status, r.stderr)
		}
		if checkGcc() {
			r := runIn(t, dir, "gcc", args...)
			if got := trigraphsIn(r.stderr); got != tt.want || r.status != tt.status {
				t.Errorf("%s %s: gcc has %q and status %d, the test wants %q and status %d", tt.file, tt.options, got, r.status, tt.want, tt.status)
			}
		}
	}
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

// TestFileNameAndTimestamp: __FILE_NAME__ is __FILE__ without its
// directories, and __TIMESTAMP__ the time the file being read was last
// changed, in local time: of the header in a header, and after a #line still
// of the file itself. gcc 13 has both.
func TestFileNameAndTimestamp(t *testing.T) {
	dir := tree(t, map[string]string{
		"sub/h.h": "h: __FILE_NAME__ __FILE__ __TIMESTAMP__\n",
		"t.c": "#include \"sub/h.h\"\nc: __FILE_NAME__ __TIMESTAMP__\n#line 7 \"x/y/z.c\"\nl: __FILE_NAME__ __FILE__ __TIMESTAMP__ __LINE__\n" +
			"#ifdef __TIMESTAMP__\n#ifdef __FILE_NAME__\ndefined\n#endif\n#endif\n",
	})
	source, header := time.Date(2001, 2, 3, 4, 5, 6, 0, time.Local), time.Date(1999, 12, 31, 23, 59, 58, 0, time.Local)
	for name, at := range map[string]time.Time{"t.c": source, "sub/h.h": header} {
		if err := os.Chtimes(filepath.Join(dir, name), at, at); err != nil {
			t.Fatal(err)
		}
	}
	want := "h: \"h.h\" \"sub/h.h\" \"Fri Dec 31 23:59:58 1999\"\nc: \"t.c\" \"Sat Feb  3 04:05:06 2001\"\n" +
		"l: \"z.c\" \"x/y/z.c\" \"Sat Feb  3 04:05:06 2001\" 7\ndefined\n"
	for _, cc := range cppCompilers(t) {
		if r := runIn(t, dir, cc, "-E", "-P", "t.c"); r.status != 0 || r.stdout != want || r.stderr != "" {
			t.Errorf("%s: status %d\n%s%s", filepath.Base(cc), r.status, r.stdout, r.stderr)
		}
	}
}

// saidOf returns the diagnostics in the output of gaston or gcc as
// "file:line: text", in their order, without severity, column and class, and
// without gcc's notes of where a file was included from.
func saidOf(stderr string) []string {
	diagnostic := regexp.MustCompile(`^(\S+?:\d+):(?:\d+:)? (?:warning: |error: )?(.*?)(?: \[.*)?$`)
	var said []string
	for _, line := range strings.Split(stderr, "\n") {
		if m := diagnostic.FindStringSubmatch(line); m != nil {
			said = append(said, m[1]+": "+m[2])
		}
	}
	return said
}

// TestIncludeForms: #include_next and #import are GNU C's. gcc 13 says so when
// it is pedantic; otherwise it calls #import deprecated, and in every mode it
// warns of a #include_next in the source file itself, where it is a #include.
// Not in a system header, nor in skipped lines. gaston said none of it.
func TestIncludeForms(t *testing.T) {
	dir := tree(t, map[string]string{
		"sys/s.h":   "#include_next <sn.h>\n#import <si.h>\n",
		"sys2/sn.h": "int sn;\n",
		"sys2/si.h": "int si;\n",
		"d1/n.h":    "int n1;\n#include_next <n.h>\n",
		"d2/n.h":    "int n2;\n",
		"d1/i.h":    "enum { I1 };\n",
		"d1/u.h":    "#import \"i.h\"\nint u1;\n",
		"t.c": "#include <s.h>\n#include_next <n.h>\n#import <i.h>\n#import \"u.h\"\n" +
			"#if 0\n#include_next <none.h>\n#import <none.h>\n#endif\nint *p[] = { &sn, &si, &n1, &n2, &u1 };\n",
	})
	const (
		nextIsGNU   = "#include_next is a GCC extension"
		primary     = "t.c:2: #include_next in primary source file"
		importIsGNU = "#import is a GCC extension"
		deprecated  = "#import is a deprecated GCC extension"
	)
	plain := []string{primary, "t.c:3: " + deprecated, "t.c:4: " + deprecated, "d1/u.h:1: " + deprecated}
	pedantic := []string{"t.c:2: " + nextIsGNU, primary, "d1/n.h:2: " + nextIsGNU, "t.c:3: " + importIsGNU, "t.c:4: " + importIsGNU, "d1/u.h:1: " + importIsGNU}
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, tt := range []struct {
		opts  string
		want  []string
		fails bool
	}{
		{"", plain, false},
		{"-std=c89", plain, false},
		{"-Wall -Wextra", plain, false},
		{"-Wno-deprecated", []string{primary}, false},
		{"-Werror", plain, true},
		{"-Werror=deprecated", plain, true},
		{"-Werror -Wno-error=deprecated", plain, true},
		{"-Werror -Wno-deprecated", []string{primary}, true},
		{"-w", nil, false},
		{"-pedantic", pedantic, false},
		{"-std=c2x -Wpedantic", pedantic, false},
		{"-pedantic -Wno-deprecated", pedantic, false},
		{"-pedantic-errors", pedantic, true},
		{"-pedantic -Werror", pedantic, true},
		{"-Werror=pedantic", pedantic, false}, // the messages have no -W name
		{"-pedantic-errors -Wno-pedantic", plain, false},
		{"-pedantic-errors -w", nil, false},
	} {
		for _, cc := range compilers {
			args := append(strings.Fields(tt.opts), "-isystem", "sys", "-isystem", "sys2", "-Id1", "-Id2", "-c", "-o", os.DevNull, "t.c")
			r := runIn(t, dir, cc, args...)
			if got := saidOf(r.stderr); !slices.Equal(got, tt.want) || (r.status != 0) != tt.fails {
				t.Errorf("%s %s: status %d, said\n\t%s\nwant\n\t%s\n%s", filepath.Base(cc), tt.opts, r.status,
					strings.Join(got, "\n\t"), strings.Join(tt.want, "\n\t"), r.stderr)
			}
		}
	}
}

// TestAssertOption: -A asserts from the command line, "-A machine=vax" as
// "#assert machine(vax)", and "-A -machine=vax" or "-A -machine" take
// assertions back. gcc 13 says nothing of the option itself; gaston did not
// know it.
func TestAssertOption(t *testing.T) {
	dir := tree(t, map[string]string{"t.c": "#if #machine(vax)\nis_vax\n#endif\n#if #system(linux)\nis_linux\n#endif\n" +
		"#if #cpu\nhas_cpu\n#endif\n#if #machine\nhas_machine\n#endif\n#if #cpu(X)\ncpu_x\n#endif\n"})
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, tt := range []struct {
		opts []string
		want string // the output, or what the error says
		said string // a warning of the command line
	}{
		{nil, "is_linux", ""},
		{[]string{"-A", "machine=vax"}, "is_vax is_linux has_machine", ""},
		{[]string{"-Amachine=vax"}, "is_vax is_linux has_machine", ""},
		{[]string{"-A", "machine(vax)"}, "is_vax is_linux has_machine", ""},
		{[]string{"-A", "machine = vax"}, "is_vax is_linux has_machine", ""},
		{[]string{"-A", "machine=(vax)"}, "is_linux has_machine", "extra tokens at end of #assert directive"}, // the answer ends at the first ")"
		{[]string{"-A", "machine=pdp"}, "is_linux has_machine", ""},
		{[]string{"-A", "-machine=vax", "-A", "machine=vax"}, "is_vax is_linux has_machine", ""},
		{[]string{"-A", "machine=vax", "-A", "-machine=vax"}, "is_linux", ""},
		{[]string{"-A", "machine=vax", "-A", "-machine=pdp"}, "is_vax is_linux has_machine", ""},
		{[]string{"-A", "machine=vax", "-A", "machine=pdp", "-A", "-machine"}, "is_linux", ""},
		{[]string{"-A", "cpu=arm", "-A", "-system"}, "has_cpu", ""},
		{[]string{"-A", "-system=linux"}, "", ""},
		{[]string{"-D", "X=1", "-A", "cpu=X"}, "is_linux has_cpu cpu_x", ""}, // the answer is not expanded
		{[]string{"-Asystem=linux"}, "is_linux", `"system" re-asserted`},
		{[]string{"-A", "machine=vax", "-A", "machine=vax"}, "is_vax is_linux has_machine", `"machine" re-asserted`},
		{[]string{"-A", "machine"}, "error", "missing '(' after predicate"},
		{[]string{"-A", "-"}, "error", "assertion without predicate"},
		{[]string{"-A", "machine="}, "error", "predicate's answer is empty"},
		{[]string{"-A", "=vax"}, "error", "predicate must be an identifier"},
	} {
		for _, cc := range compilers {
			for _, mode := range []string{"", "-pedantic", "-w"} {
				r := runIn(t, dir, cc, append(append(strings.Fields(mode), tt.opts...), "-E", "-P", "t.c")...)
				said := saidOf(strings.NewReplacer("<command-line>:", "cmd:0:", "<cmdline>:1:", "cmd:0:").Replace(r.stderr))
				said = slices.DeleteFunc(said, func(line string) bool { return !strings.HasPrefix(line, "cmd:0:") })
				wantSaid := []string(nil)
				if tt.said != "" && (mode != "-w" || tt.want == "error") {
					wantSaid = []string{"cmd:0: " + tt.said}
				}
				ok := r.status == 0 && ppTokens(r.stdout) == ppTokens(tt.want)
				if tt.want == "error" {
					ok = r.status != 0
				}
				if !ok || !slices.Equal(said, wantSaid) {
					t.Errorf("%s %s %q: status %d, output %q, want %q; said %q, want %q", filepath.Base(cc), mode, tt.opts,
						r.status, strings.Join(strings.Fields(r.stdout), " "), tt.want, said, wantSaid)
				}
			}
		}
	}
}
