package main

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// visPrograms are the sources of testdata/pragma_visibility, each with the
// warnings gcc 13 gives for it, as "line: text". only are options that gaston
// needs and gcc 13 does not.
var visPrograms = []struct {
	name  string
	only  []string
	warns []string
}{
	// Every kind of declaration under a push, nested pushes, attributes
	// that go before the pragma, tentative definitions, a pop too many.
	{"decls", nil, []string{"42: no matching push for '#pragma GCC visibility pop'"}},
	// Which declaration of a symbol decides, and pragmas in a line and in a
	// function body.
	{"order", nil, []string{
		"20: redeclaration of 'prag_then_attr' with different visibility (old visibility preserved)",
		"21: redeclaration of 'prag_then_attr_fn' with different visibility (old visibility preserved)",
	}},
	// The forms gcc warns about, some of which push all the same.
	{"forms", nil, []string{
		"1: '#pragma GCC visibility' must be followed by 'push' or 'pop'",
		"2: missing '(' after '#pragma GCC visibility push' - ignored",
		"3: malformed '#pragma GCC visibility push'",
		"4: '#pragma GCC visibility push()' must specify 'default', 'internal', 'hidden' or 'protected'",
		"5: missing '(' after '#pragma GCC visibility push' - ignored",
		"6: junk at end of '#pragma GCC visibility'",
		"8: junk at end of '#pragma GCC visibility'",
		"11: junk at end of '#pragma GCC visibility'",
		"12: '#pragma GCC visibility' must be followed by 'push' or 'pop'",
		"13: malformed '#pragma GCC visibility push'",
		"14: '#pragma GCC visibility push()' must specify 'default', 'internal', 'hidden' or 'protected'",
		"20: '#pragma GCC visibility' must be followed by 'push' or 'pop'",
	}},
	// A pragma right before and right behind a declaration and a function,
	// several declarators, an old-style definition whose parameters have the
	// names of objects, a push that a function body leaves open.
	{"places", nil, []string{
		"37: redeclaration of 'attr_a' with different visibility (old visibility preserved)",
		"40: '#pragma GCC visibility push()' must specify 'default', 'internal', 'hidden' or 'protected'",
	}},
	// A function declared by its call has no visibility from the pragma.
	{"implicit", []string{"-fpermissive"}, []string{"2: implicit declaration of function 'not_declared'"}},
	// push(default) around the system's headers, as libraries have it.
	{"include", nil, nil},
}

var (
	gccColumn = regexp.MustCompile(`^(\d+):\d+: `)
	gccOption = regexp.MustCompile(` \[-W[^\]]*\]$`)
)

// warningLines returns the warnings in a compiler's output about file as
// "line: text", without gcc's column, quotes and option name, in the order of
// the lines: gaston has those of its preprocessor first.
func warningLines(stderr, file string) []string {
	var out []string
	for _, line := range strings.Split(stderr, "\n") {
		rest, ok := strings.CutPrefix(line, file+":")
		if !ok {
			continue
		}
		rest = gccColumn.ReplaceAllString(rest, "$1: ")
		at, text, ok := strings.Cut(rest, ": warning: ")
		if !ok {
			continue
		}
		text = strings.NewReplacer("‘", "'", "’", "'").Replace(gccOption.ReplaceAllString(text, ""))
		out = append(out, at+": "+text)
	}
	lineOf := func(w string) int {
		n, _ := strconv.Atoi(w[:strings.IndexByte(w, ':')])
		return n
	}
	sort.SliceStable(out, func(i, j int) bool { return lineOf(out[i]) < lineOf(out[j]) })
	return out
}

// TestPragmaVisibility: the symbols of an object compiled under #pragma GCC
// visibility have the visibility gcc gives them, and the warnings are gcc's.
// The .want files are symbolAttrs of gcc 13's objects.
func TestPragmaVisibility(t *testing.T) {
	bin := driverBin(t)
	src, err := filepath.Abs("testdata/pragma_visibility")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, p := range visPrograms {
		t.Run(p.name, func(t *testing.T) {
			file := p.name + ".c"
			data, err := os.ReadFile(filepath.Join(src, p.name+".want"))
			if err != nil {
				t.Fatal(err)
			}
			want := strings.TrimSpace(string(data))
			compilers := map[string][]string{bin: p.only}
			if checkGcc() {
				compilers["gcc"] = nil
			}
			for compiler, flags := range compilers {
				obj := filepath.Join(dir, p.name+"."+filepath.Base(compiler)+".o")
				got := runIn(t, src, compiler, append(flags, "-c", "-o", obj, file)...)
				if got.status != 0 {
					t.Fatalf("%s: %s", compiler, got.stderr)
				}
				if syms := strings.Join(symbolAttrs(t, obj), "\n"); syms != want {
					t.Errorf("%s: symbols\n%s", compiler, firstDifference(syms, want))
				}
				warns := strings.Join(warningLines(got.stderr, file), "\n")
				if w := strings.Join(p.warns, "\n"); warns != w {
					t.Errorf("%s: warnings\n%s\nwant\n%s", compiler, warns, w)
				}
			}
		})
	}
}

// TestPragmaVisibilityOptions: the warnings about the pragma are of the class
// -Wpragmas, and the one about a second visibility has no class.
func TestPragmaVisibilityOptions(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{
		"pop.c": "#pragma GCC visibility pop\nint x;\n",
		"two.c": "int x __attribute__((visibility(\"hidden\")));\nint x __attribute__((visibility(\"default\")));\n",
	})
	for _, c := range []struct {
		file, opts string
		warnings   int
		fails      bool
	}{
		{"pop.c", "", 1, false},
		{"pop.c", "-Wno-pragmas", 0, false},
		{"pop.c", "-w", 0, false},
		{"pop.c", "-Werror=pragmas", 0, true},
		{"pop.c", "-Werror", 0, true},
		{"pop.c", "-Werror -Wno-error=pragmas", 1, false},
		{"pop.c", "-pedantic-errors", 1, false},
		{"two.c", "", 1, false},
		{"two.c", "-Wno-attributes", 1, false},
		{"two.c", "-w", 0, false},
		{"two.c", "-Werror", 0, true},
		{"two.c", "-pedantic-errors", 1, false},
	} {
		for _, compiler := range []string{bin, "gcc"} {
			if compiler == "gcc" && !checkGcc() {
				continue
			}
			args := append(strings.Fields(c.opts), "-c", "-o", os.DevNull, c.file)
			got := runIn(t, dir, compiler, args...)
			if n := strings.Count(got.stderr, "warning: "); n != c.warnings || (got.status != 0) != c.fails {
				t.Errorf("%s %s %s: %d warnings, status %d; want %d, fails %v\n%s",
					filepath.Base(compiler), c.opts, c.file, n, got.status, c.warnings, c.fails, got.stderr)
			}
		}
	}
}

// TestPragmaVisibilityCpp: -E leaves the pragma to the compiler, on a line of
// its own and with its macros not expanded, as gcc does, and what -E wrote
// compiles to the same symbols.
func TestPragmaVisibilityCpp(t *testing.T) {
	bin := driverBin(t)
	const src = "#define hidden default\nint a;\n#pragma GCC visibility push(hidden)\n" +
		"int b; _Pragma(\"GCC visibility push(protected)\") int c; _Pragma(\"GCC visibility pop\") int d;\n" +
		"#pragma GCC visibility pop\nint e;\n"
	const want = "int a;\n#pragma GCC visibility push(hidden)\nint b;\n#pragma GCC visibility push(protected)\n" +
		" int c;\n#pragma GCC visibility pop\n int d;\n#pragma GCC visibility pop\nint e;\n"
	dir := tree(t, map[string]string{"v.c": src})
	for _, compiler := range []string{bin, "gcc"} {
		if compiler == "gcc" && !checkGcc() {
			continue
		}
		got := runIn(t, dir, compiler, "-E", "-P", "v.c")
		if got.status != 0 || got.stdout != want {
			t.Errorf("%s -E -P:\n%s%s\nwant\n%s", filepath.Base(compiler), got.stdout, got.stderr, want)
		}
	}
	var syms [2]string
	for i, file := range []string{"v.c", "v.i"} {
		if file == "v.i" {
			if got := runIn(t, dir, bin, "-E", "-o", "v.i", "v.c"); got.status != 0 {
				t.Fatal(got.stderr)
			}
		}
		obj := filepath.Join(dir, strconv.Itoa(i)+".o")
		if got := runIn(t, dir, bin, "-c", "-o", obj, file); got.status != 0 || got.stderr != "" {
			t.Fatalf("%s: %s", file, got.stderr)
		}
		syms[i] = strings.Join(symbolAttrs(t, obj), "\n")
	}
	const wantSyms = "a STB_GLOBAL STV_DEFAULT defined\nb STB_GLOBAL STV_HIDDEN defined\nc STB_GLOBAL STV_PROTECTED defined\n" +
		"d STB_GLOBAL STV_HIDDEN defined\ne STB_GLOBAL STV_DEFAULT defined"
	if syms[0] != wantSyms || syms[1] != wantSyms {
		t.Errorf("symbols of v.c:\n%s\nof v.i:\n%s\nwant\n%s", syms[0], syms[1], wantSyms)
	}
}
