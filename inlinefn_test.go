package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// inlineStatics are the declarations that the cases share: an object and a
// function with internal linkage.
const inlineStatics = "static int s; static int sf(void) { return 1; }\n"

// inlineCases are translation units with what gcc 13 says of each without
// being asked, as "line: text" in the order of the lines. With -pedantic-errors
// and with -Werror each is an error, with -w none is given.
var inlineCases = []struct {
	opts string
	src  string
	want []string
}{
	// Declared and never defined.
	{"", "inline int f(void);", []string{"1: inline function 'f' declared but never defined"}},
	{"", "extern inline int f(void);", []string{"1: inline function 'f' declared but never defined"}},
	{"", "__inline__ int f(void);\nint g(void) { return f(); }", []string{"1: inline function 'f' declared but never defined"}},
	{"", "inline int f(void);\ninline int f(void);", []string{"2: inline function 'f' declared but never defined"}},
	{"", "int f(void);\ninline int f(void);", []string{"2: inline function 'f' declared but never defined"}},
	{"", "inline int f(void);\nextern int f(void);", []string{"2: inline function 'f' declared but never defined"}},
	{"", "inline int f(void);\nint f(void);\nint g(void);", []string{"2: inline function 'f' declared but never defined"}},
	{"", "inline int f(void), g(void);", []string{"1: inline function 'f' declared but never defined", "1: inline function 'g' declared but never defined"}},
	{"", "void g(void) { extern inline int f(void); (void)f; }", []string{"1: inline function 'f' declared but never defined"}},
	{"", "inline int f(void);\nstatic int f(void) { return 1; }\nint g(void) { return f(); }", []string{"1: inline function 'f' declared but never defined"}},
	{"", "inline int f(void);\nint f(void) { return 1; }", nil},
	{"", "inline int f(void);\ninline int f(void) { return 1; }", nil},
	{"", "inline int f(void) { return 1; }\ninline int f(void);", nil},
	{"", "static inline int f(void);\nstatic int g(void); inline int g(void);", nil},
	{"", "inline int f(void) __attribute__((gnu_inline));", nil},
	{"-std=gnu89", "inline int f(void);\nextern inline int g(void);", nil},
	{"-fgnu89-inline", "inline int f(void);\nextern inline int g(void);", nil},

	// An object with static storage that an inline definition declares.
	{"", "inline int f(void) { static int k; return k++; }", []string{"1: 'k' is static but declared in inline function 'f' which is not static"}},
	{"", "inline int f(void) {\n\tstatic int k, m;\n\tstatic char *p;\n\treturn k + m + (p != 0); }", []string{
		"2: 'k' is static but declared in inline function 'f' which is not static",
		"2: 'm' is static but declared in inline function 'f' which is not static",
		"3: 'p' is static but declared in inline function 'f' which is not static"}},
	{"", "inline int f(void) { { static struct { int a; } v; return v.a; } }", []string{"1: 'v' is static but declared in inline function 'f' which is not static"}},
	{"", "inline int f(void) { static _Thread_local int t; static volatile int v; return t + v; }", []string{
		"1: 't' is static but declared in inline function 'f' which is not static",
		"1: 'v' is static but declared in inline function 'f' which is not static"}},
	{"", "inline int f(void) { static const int c = 1; static char *const q = 0; static const char r[2] = \"a\"; return c + (q != 0) + r[0]; }", nil},
	{"", "int pub; inline int f(void) { extern int x; static int *const z = &pub; return x + *z; }", nil},
	{"", "static inline int f(void) { static int k; return k++; }", nil},
	{"", "extern inline int f(void) { static int k; return k++; }", nil},
	{"", "inline int f(void) { static int k; return k++; }\nextern int f(void);", nil},
	{"", "inline int f(void) { static int k; return k++; }\nint f(void);", nil},
	{"", "int f(void);\ninline int f(void) { static int k; return k++; }", nil},
	{"", "inline int f(void);\nint f(void) { static int k; return k++; }", nil},
	{"", "int f(void) { static int k; return k++; }", nil},
	{"", "__attribute__((gnu_inline)) inline int f(void) { static int k; return k++; }", nil},
	{"", "__attribute__((gnu_inline)) extern inline int f(void) { static int k; return k++; }", []string{"1: 'k' is static but declared in inline function 'f' which is not static"}},
	{"", "inline __attribute__((always_inline)) int f(void) { static int k; return k++; }", []string{"1: 'k' is static but declared in inline function 'f' which is not static"}},
	{"-std=gnu89", "inline int f(void) { static int k; return k++; }", nil},
	{"-std=gnu89", "extern inline int f(void) { static int k; return k++; }", []string{"1: 'k' is static but declared in inline function 'f' which is not static"}},
	{"-fgnu89-inline", "inline int f(void) { static int k; return k++; }\nextern inline int g(void) { static int k; return k++; }", []string{"2: 'k' is static but declared in inline function 'g' which is not static"}},

	// An identifier with internal linkage that an inline definition uses.
	{"", inlineStatics + "inline int f(void) { return s; }", []string{"2: 's' is static but used in inline function 'f' which is not static"}},
	{"", inlineStatics + "inline int f(void) { return sf(); }", []string{"2: 'sf' is static but used in inline function 'f' which is not static"}},
	{"", inlineStatics + "inline int f(void) { return s\n\t+ s; }", []string{
		"2: 's' is static but used in inline function 'f' which is not static",
		"3: 's' is static but used in inline function 'f' which is not static"}},
	{"", inlineStatics + "inline int f(void) { return sizeof s; }", []string{"2: 's' is static but used in inline function 'f' which is not static"}},
	{"", inlineStatics + "inline int f(void) { return (&s != 0) + (sf != 0); }", []string{
		"2: 's' is static but used in inline function 'f' which is not static",
		"2: 'sf' is static but used in inline function 'f' which is not static"}},
	{"", "static const int c = 1;\ninline int f(void) { return c; }", []string{"2: 'c' is static but used in inline function 'f' which is not static"}},
	{"", inlineStatics + "inline int f(void) { return __extension__ ({ static int in; in + s; }); }", []string{
		"2: 'in' is static but declared in inline function 'f' which is not static",
		"2: 's' is static but used in inline function 'f' which is not static"}},
	{"", inlineStatics + "inline int f(int a[sizeof s]) { return a[0] + sizeof(struct { int b[sizeof s]; }); }", []string{"2: 's' is static but used in inline function 'f' which is not static"}},
	{"", inlineStatics + "inline int f(int s) { int sf = 2; return s + sf; }", nil},
	{"", inlineStatics + "inline int f(int (*sf)(void)) { struct t { int s; } v = { 1 }; goto s; s: return v.s + sf(); }", nil},
	{"", inlineStatics + "inline int f(void) { static const int k = 1; { int s = 0; return s + k; } }", nil},
	{"", inlineStatics + "static inline int f(void) { return s + sf(); }\nextern inline int g(void) { return s + sf(); }", nil},
	{"", inlineStatics + "inline int f(void) { return s; }\nint f(void);", nil},
	{"", inlineStatics + "int (*fp)(void) = sf; int *ip = &s;\ninline int f(void) { return 0; }\nint g(int a[sizeof s]) { return a[0] + s; }", nil},
	{"", "int pub; extern int ext;\ninline int f(void) { return pub + ext + __func__[0]; }", nil},
	{"-std=gnu89", inlineStatics + "inline int f(void) { return s; }\nextern inline int g(void) { return s; }", []string{"3: 's' is static but used in inline function 'g' which is not static"}},

	// main, in a hosted program, is no inline function at all.
	{"", "inline int main(void);\nint main(void) { return 0; }", []string{"1: cannot inline function 'main'"}},
	{"", "int main(void) { extern inline int main(void); return 0; }", []string{"1: cannot inline function 'main'"}},
	{"", "static int s;\ninline int main(void) { static int k; return s + k; }", []string{"2: cannot inline function 'main'"}},
	{"-std=gnu89", "inline int main(void);\nint main(void) { return 0; }", []string{"1: cannot inline function 'main'"}},
	{"-ffreestanding", "inline int main(void);\nint main(void) { return 0; }", nil},
	{"-ffreestanding", "static int s;\ninline int main(void) { return s; }", []string{"2: 's' is static but used in inline function 'main' which is not static"}},
	{"-ffreestanding -fhosted", "inline int main(void);\nint main(void) { return 0; }", []string{"1: cannot inline function 'main'"}},

	// Only a function is inline.
	{"", "void f(inline int a);", []string{"1: parameter 'a' declared 'inline'"}},
	{"", "void f(inline int a) { }\nvoid g(inline int);", []string{"1: parameter 'a' declared 'inline'", "2: parameter '({anonymous})' declared 'inline'"}},
	{"", "void f(int (*p)(inline int q));", []string{"1: parameter 'q' declared 'inline'"}},
	{"", "void f(a) inline int a; { }", []string{"1: parameter 'a' declared 'inline'"}},
	{"", "inline int v;\nvoid f(void) { inline int loc; }", []string{"1: variable 'v' declared 'inline'", "2: variable 'loc' declared 'inline'"}},
	{"", "typedef inline int T;", []string{"1: typedef 'T' declared 'inline'"}},
}

// inlineSaid compiles file in dir with cc and returns the exit status and the
// diagnostics as "line: text", without the severity and the class.
func inlineSaid(t *testing.T, dir, cc, file string, opts ...string) (int, []string) {
	t.Helper()
	diagnostic := regexp.MustCompile(`^` + regexp.QuoteMeta(file) + `:(\d+):(?:\d+:)? (?:warning: |error: )?(.*?)(?: \[.*)?$`)
	r := runIn(t, dir, cc, append(opts, "-c", "-o", os.DevNull, file)...)
	var lines []string
	for _, line := range strings.Split(r.stderr, "\n") {
		if m := diagnostic.FindStringSubmatch(line); m != nil && !strings.HasPrefix(m[2], "note: previous ") { // gcc's note points at the other declaration
			lines = append(lines, fmt.Sprintf("%s: %s", m[1], m[2]))
		}
	}
	slices.Sort(lines)
	return r.status, lines
}

// TestInlineC99: what C99 asks of inline functions is reported as gcc 13
// reports it, by default, and is an error with -pedantic-errors.
func TestInlineC99(t *testing.T) {
	for _, tt := range inlineCases {
		saidInModes(t, tt.opts, tt.src, tt.want)
	}
}

// saidInModes checks that of src, compiled with opts, gaston and gcc say want,
// which they report as GCC's pedwarns without a -W name are reported: a
// warning, an error with -pedantic-errors or -Werror, nothing with -w.
func saidInModes(t *testing.T, opts, src string, want []string) {
	t.Helper()
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	dir := tree(t, map[string]string{"t.c": src + "\n"})
	want = slices.Clone(want)
	slices.Sort(want)
	for _, cc := range compilers {
		name := fmt.Sprintf("%s %s: %s", filepath.Base(cc), opts, src)
		for _, mode := range []struct {
			opt    string
			silent bool
			fails  bool
		}{
			{"", false, false},
			{"-pedantic-errors", false, len(want) > 0},
			{"-Werror", false, len(want) > 0},
			{"-Werror=pedantic", false, false},
			{"-w", true, false},
		} {
			status, got := inlineSaid(t, dir, cc, "t.c", append(strings.Fields(opts), strings.Fields(mode.opt)...)...)
			expect := want
			if mode.silent {
				expect = nil
			}
			if !slices.Equal(got, expect) || (status != 0) != mode.fails {
				t.Errorf("%s [%s]: status %d, said\n\t%s\nwant\n\t%s", name, mode.opt, status, strings.Join(got, "\n\t"), strings.Join(expect, "\n\t"))
			}
		}
	}
}

// TestInlineThenStatic: a declaration that says static may follow one that
// says inline if that one does not define the function for other files, which
// is "inline" in C99 and "extern inline" in GNU C90.
func TestInlineThenStatic(t *testing.T) {
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, tt := range []struct {
		opts, src string
		ok        bool
	}{
		{"", "inline int f(void);\nstatic int f(void) { return 1; }\nint g(void) { return f(); }", true},
		{"", "extern inline int f(void);\nstatic int f(void) { return 1; }", false},
		{"", "int f(void);\nstatic int f(void) { return 1; }", false},
		{"-std=gnu89", "inline int f(void);\nstatic int f(void) { return 1; }", false},
		{"-std=gnu89", "extern inline int f(void);\nstatic int f(void) { return 1; }\nint g(void) { return f(); }", true},
		{"-fgnu89-inline", "inline int f(void);\nstatic int f(void) { return 1; }", false},
		{"-std=gnu89", "static int f(void);\ninline int f(void) { return 1; }\nint g(void) { return f(); }", true},
	} {
		dir := tree(t, map[string]string{"t.c": tt.src + "\n"})
		for _, cc := range compilers {
			r := runIn(t, dir, cc, append(strings.Fields(tt.opts), "-c", "-o", os.DevNull, "t.c")...)
			if (r.status == 0) != tt.ok || !tt.ok && !strings.Contains(r.stderr, "static declaration of 'f' follows non-static declaration") {
				t.Errorf("%s %s: %s\n\tstatus %d, want ok %v:\n%s", filepath.Base(cc), tt.opts, tt.src, r.status, tt.ok, r.stderr)
			}
		}
	}
}

// TestInlineC99SystemHeader: nothing of it is said of a system header, but
// that a function which it declares inline is never defined: gcc says so when
// the file ends, and that is the program's.
func TestInlineC99SystemHeader(t *testing.T) {
	header := "static int hidden;\ninline int peek(void) { static int calls; return hidden + calls++; }\n" +
		"void with(inline int a);\n"
	dir := tree(t, map[string]string{
		"sys/s.h": header,
		"sys/n.h": "inline int never(void);\n",
		"t.c":     "#include <s.h>\nint x;\n",
		"n.c":     "#include <n.h>\nint x;\n",
	})
	for _, cc := range []string{driverBin(t), "gcc"} {
		if cc == "gcc" && !checkGcc() {
			continue
		}
		for _, opts := range []string{"-isystem sys", "-isystem sys -pedantic-errors", "-isystem sys -Werror"} {
			if status, got := inlineSaid(t, dir, cc, "t.c", strings.Fields(opts)...); status != 0 || len(got) > 0 {
				t.Errorf("%s %s: status %d, said %q", filepath.Base(cc), opts, status, got)
			}
		}
		// The same header as the program's own: three things to say.
		r := runIn(t, dir, cc, "-I", "sys", "-c", "-o", os.DevNull, "t.c")
		if r.status != 0 || strings.Count(r.stderr, "s.h:") < 3 {
			t.Errorf("%s -I sys: status %d:\n%s", filepath.Base(cc), r.status, r.stderr)
		}
		if r := runIn(t, dir, cc, "-I", "sys", "-pedantic-errors", "-c", "-o", os.DevNull, "t.c"); r.status == 0 {
			t.Errorf("%s -I sys -pedantic-errors: status %d:\n%s", filepath.Base(cc), r.status, r.stderr)
		}
		for _, tt := range []struct {
			opts  string
			fails bool
			said  int
		}{
			{"-isystem sys", false, 1},
			{"-isystem sys -pedantic-errors", true, 1},
			{"-isystem sys -Werror", true, 1},
			{"-isystem sys -w", false, 0},
		} {
			r := runIn(t, dir, cc, append(strings.Fields(tt.opts), "-c", "-o", os.DevNull, "n.c")...)
			if (r.status != 0) != tt.fails || strings.Count(r.stderr, "inline function 'never' declared but never defined") != tt.said {
				t.Errorf("%s %s n.c: status %d:\n%s", filepath.Base(cc), tt.opts, r.status, r.stderr)
			}
		}
	}
}

// TestInlineC99Program: of testdata/oldc/inline_c99.c, which TestOldCPrograms
// runs, gaston says what gcc says: inline_c99.said is gcc's list.
func TestInlineC99Program(t *testing.T) {
	text, err := os.ReadFile(filepath.Join("testdata", "oldc", "inline_c99.said"))
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.TrimSpace(string(text)), "\n")
	slices.Sort(want)
	for _, cc := range []string{driverBin(t), "gcc"} {
		if cc == "gcc" && !checkGcc() {
			continue
		}
		name := filepath.Base(cc)
		if status, got := inlineSaid(t, filepath.Join("testdata", "oldc"), cc, "inline_c99.c"); status != 0 || !slices.Equal(got, want) {
			t.Errorf("%s: status %d, said\n%s\nwant\n%s", name, status, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if status, got := inlineSaid(t, filepath.Join("testdata", "oldc"), cc, "inline_c99.c", "-pedantic-errors"); status == 0 || !slices.Equal(got, want) {
			t.Errorf("%s -pedantic-errors: status %d, said\n%s\nwant\n%s", name, status, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}
