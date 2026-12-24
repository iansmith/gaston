package main

import (
	"fmt"
	"testing"
)

// TestFileFuncName: __func__ outside of functions, which gaston did not know
// there. gcc 13 has an empty string for it and says so, by default.
func TestFileFuncName(t *testing.T) {
	const (
		plain    = "-std=gnu17"
		failing  = "-std=c2x -pedantic-errors"
		pedantic = "-std=gnu17 -pedantic"
		outside  = "1: '__func__' is not defined outside of function scope"
	)
	files := map[string]string{"t.h": "#pragma GCC system_header\nstatic const char *p = __func__;\n", "sys.c": "#include \"t.h\"\n"}
	rows := []saidRow{{"sys.c", plain, nil, false}}
	add := func(src string, times int) string {
		name := fmt.Sprintf("f%d.c", len(files))
		files[name] = src + "\n"
		var want []string
		for range times {
			want = append(want, outside)
		}
		rows = append(rows, saidRow{name, plain, want, false})
		return name
	}
	for _, src := range []string{
		"const char *p = __func__;",
		"int n = sizeof __func__;",
		"int a[__builtin_strlen(__func__) + 1];",
		"struct s { char a[sizeof __func__]; };",
		"const char *p = __extension__ __func__;",
		"int f(int a[sizeof __func__]) { return a[0]; }",
		"const char *f(void) { return __func__; } const char *p = __func__; const char *g(void) { return __func__; }",
	} {
		rows = append(rows, saidRow{add(src, 1), failing, []string{outside}, true})
	}
	add("const char *p = __func__, *q = __func__;", 2)
	add("const char *f(void) { extern int g(int a[sizeof __func__]); return __func__; }", 0)
	for _, word := range []string{"__FUNCTION__", "__PRETTY_FUNCTION__"} {
		says := []string{"1: ISO C does not support '" + word + "' predefined identifier"}
		name := add("const char *p = "+word+";", 0)
		rows = append(rows, saidRow{name, pedantic, says, false}, saidRow{name, failing, says, true})
	}
	checkSaid(t, tree(t, files), rows)
}

// TestStringFoldOfBlock: gcc's string functions read the arrays of the file
// and neither the static ones of a block nor __func__ in a function, of which
// it reads an element all the same. gaston read them all, and had no value for
// the zero at the end.
func TestStringFoldOfBlock(t *testing.T) {
	checkForms(t, []struct{ src, want string }{
		{`static const char s[] = "f"; int f(void) { static int n = __builtin_strlen(s); return n; }`, "...."},
		{`int f(void) { static const char s[] = "f"; static int n = __builtin_strlen(s); return n; }`, "EEEE"},
		{`int f(void) { static const char s[] = "f"; { static int n = __builtin_strcmp(s, "f"); return n; } }`, "EEEE"},
		{`int f(int c) { static const char s[] = "f"; switch (c) { case __builtin_strlen(s): return 1; } return 0; }`, "EEEE"},
		{`int f(void) { static int n = __builtin_strlen(__func__); return n; }`, "EEEE"},
		{`int f(void) { static int n = __builtin_strcmp(__func__, "f"); return n; }`, "EEEE"},
		{`int f(void) { static const char s[] = "f"; static int n = s[0]; return n; }`, "...."},
		{`int f(void) { static int n = __func__[0] + __func__[1]; return n; }`, "...."},
		{`static const char s[] = ""; char c = s[0];`, "...."},
		{`static const char s[4] = "ab"; char c = s[2];`, "...."},
		{`static const char s[4] = "ab"; char c = s[3];`, "EEEE"},
		{`static const char s[2][3] = { "ab", "" }; char c = s[1][0] + s[0][2];`, "...."},
	})
}
