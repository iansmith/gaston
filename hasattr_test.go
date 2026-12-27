package main

import (
	"bytes"
	"fmt"
	"hash/crc32"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestHasAttributeBuiltin: __builtin_has_attribute answers as gcc 13 does, for
// every attribute in every place where gcc takes it (places.txt) and for the
// assertions of the other files of testdata/hasattr. With GASTON_CHECK_GCC set
// gcc has to agree with these.
func TestHasAttributeBuiltin(t *testing.T) {
	files, err := filepath.Glob("testdata/hasattr/*.c")
	if err != nil || len(files) != 9 {
		t.Fatalf("%d files, %v", len(files), err)
	}
	places := filepath.Join(t.TempDir(), "places.c")
	if err := os.WriteFile(places, hasAttrPlaces(t), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, f := range append(files, places) {
		t.Run(filepath.Base(f), func(t *testing.T) {
			t.Parallel()
			checkAssertions(t, f)
		})
	}
}

// checkAssertions compiles the file f, in the dialect gnu2x.
func checkAssertions(t *testing.T, f string) {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.Command(driverBin(t), "-w", "-std=gnu2x", "-c", "-o", filepath.Join(dir, "a.o"), f).CombinedOutput(); err != nil {
		t.Errorf("gaston: %v\n%.2000s", err, out)
	}
	if os.Getenv("GASTON_CHECK_GCC") != "" {
		if out, err := exec.Command("gcc", "-w", "-std=gnu2x", "-c", "-o", filepath.Join(dir, "b.o"), f).CombinedOutput(); err != nil {
			t.Errorf("gcc: %v\n%.2000s", err, out)
		}
	}
}

// hasAttrPlaces makes a program of places.txt, with a declaration of its own
// for each attribute in each place.
func hasAttrPlaces(t *testing.T) []byte {
	text, err := os.ReadFile("testdata/hasattr/places.txt")
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	b.WriteString("static void cl(void *p) {}\nint tgt;\n")
	names, n := regexp.MustCompile(`\b[xsyXYQ]\b`), 0
	for _, line := range strings.Split(strings.TrimSpace(string(text)), "\n") {
		if line[0] == '#' {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 4 {
			t.Fatalf("%d fields: %s", len(f), line)
		}
		for i, not := range []string{"", "!"} {
			for _, a := range strings.Fields(f[2+i]) {
				n++
				own := func(s string) string { return names.ReplaceAllString(s, fmt.Sprintf("${0}%d", n)) }
				kind, decl, local := strings.Cut(f[0], " ")
				if !local || len(kind) != 1 {
					kind, decl = "", f[0]
				}
				a = strings.ReplaceAll(a, `"q"`, fmt.Sprintf(`"q%d"`, n))
				decl = strings.ReplaceAll(own(decl), "@", "__attribute__(("+a+"))")
				name, _, _ := strings.Cut(a, "(")
				assert := fmt.Sprintf("_Static_assert(%s__builtin_has_attribute(%s, %s), \"%s of %s\");", not, own(f[1]), name, name, f[0])
				switch kind {
				case "L":
					fmt.Fprintf(&b, "void f%d(void) { %s %s }\n", n, decl, assert)
				case "R":
					fmt.Fprintf(&b, "void f%d(%s) { %s }\n", n, decl, assert)
				default:
					fmt.Fprintf(&b, "%s\n%s\n", decl, assert)
				}
			}
		}
	}
	if n != 2550 {
		t.Errorf("%d attributes in places", n)
	}
	return b.Bytes()
}

// TestHasAttributeErrors: what is no attribute or no operand is an error, and
// so is what gaston does not answer.
func TestHasAttributeErrors(t *testing.T) {
	for _, tt := range []struct{ query, want string }{
		{"x, nosuch", "unknown attribute 'nosuch'"},
		{"nope, aligned", "undefined variable 'nope'"},
		{"x, aligned(3)", "not a positive power of 2"},
		{"x, ", "expected the name of an attribute"},
		{"x", "syntax error"},
		{"x, packed, aligned", "syntax error"},
		{"x, format(printf)", "wrong number of arguments specified for 'format' attribute"},
		{"f, malloc(f, 1)", "'malloc' with arguments is not supported"},
		{`f, no_sanitize("address")`, "'no_sanitize' with arguments is not supported"},
		{"s, warn_if_not_aligned(8)", "'warn_if_not_aligned' with arguments is not supported"},
		{"__builtin_nosuch, const", "undefined variable '__builtin_nosuch'"},
		{"a + 1, aligned", "not supported for the value of an operator"},
		{"s.b, packed", "'b'"},
	} {
		src := "typedef int A __attribute__((aligned(16))); A a; int x, f(void); struct { int a; } s;\n" +
			"int g(void) { return __builtin_has_attribute(" + tt.query + "); }\n"
		file := filepath.Join(t.TempDir(), "e.c")
		if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(driverBin(t), "-c", "-o", os.DevNull, file).CombinedOutput()
		if err == nil || !strings.Contains(string(out), tt.want) {
			t.Errorf("%s: %v\n%s", tt.query, err, out)
		}
	}
}

// TestLibraryAttributes: the attributes of every built-in function that gaston
// has (builtinAttrs), which for the mathematical ones depend on the options.
// The number of them and the checksum are those of the output of gcc 13, which
// GASTON_CHECK_GCC compares name by name.
func TestLibraryAttributes(t *testing.T) {
	asked := strings.Fields("noreturn const pure nothrow leaf malloc cold returns_twice returns_nonnull " +
		"warn_unused_result transaction_pure nonnull nonnull(1) nonnull(2) nonnull(3) nonnull(4) alloc_size " +
		"alloc_size(1) alloc_size(2) format format(printf,1,2) format(scanf,1,2) format(strftime,1,2) " +
		"format_arg sentinel sentinel(1) unused noinline")
	names := gastonBuiltinNames()
	slices.Sort(names)
	var b bytes.Buffer
	b.WriteString("int puts(const char *);\n#define H(f, ...) '0' + __builtin_has_attribute(f, __VA_ARGS__)\nint main(void) {\n")
	for _, name := range names {
		if !alwaysBuiltin(name) {
			continue // a plain name needs a declaration, and has the same ones
		}
		fmt.Fprintf(&b, "\t{ static const char s[] = {")
		for _, a := range asked {
			fmt.Fprintf(&b, "H(%s, %s), ", name, a)
		}
		fmt.Fprintf(&b, "0}; puts(\"%s\"); puts(s); }\n", name)
	}
	b.WriteString("}\n")
	src := filepath.Join(t.TempDir(), "all.c")
	if err := os.WriteFile(src, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		opts string
		ones int
		sum  uint32
	}{
		{"", 2260, 0xe91e52a3},
		{"-fno-math-errno", 2398, 0x2db44345},
		{"-frounding-math", 2260, 0x567a0f42},
		{"-fno-math-errno -frounding-math", 2398, 0xef01f41d},
	} {
		t.Run(tt.opts, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			obj, bin := filepath.Join(dir, "p.o"), filepath.Join(dir, "p")
			compile := func(cc string, args ...string) {
				if out, err := exec.Command(cc, slices.Concat(strings.Fields(tt.opts), []string{"-w", src}, args)...).CombinedOutput(); err != nil {
					t.Fatalf("%s: %v\n%.2000s", cc, err, out)
				}
			}
			compile(driverBin(t), "-c", "-o", obj)
			if err := link(bin, []string{obj, buildLibgastonc(t)}); err != nil {
				t.Fatal(err)
			}
			got := runOutput(t, bin)
			ones := 0
			for i, line := range strings.Split(got, "\n") {
				if i%2 == 1 {
					ones += strings.Count(line, "1")
				}
			}
			if sum := crc32.ChecksumIEEE([]byte(got)); ones != tt.ones || sum != tt.sum {
				t.Errorf("%d attributes, checksum %#x; want %d, %#x", ones, sum, tt.ones, tt.sum)
			}
			if os.Getenv("GASTON_CHECK_GCC") != "" {
				compile("gcc", "-o", bin)
				if want := runOutput(t, bin); got != want {
					t.Error(firstDifference(got, want))
				}
			}
		})
	}
}

// TestLibraryAttributesOptions: a library function is the built-in one under
// its own name unless an option says otherwise.
func TestLibraryAttributesOptions(t *testing.T) {
	for _, tt := range []struct{ opts, yes, no string }{
		{"-fno-builtin", "__builtin_abs", "abs"},
		{"-ffreestanding", "__builtin_abs", "abs"},
		{"-fno-builtin-abs", "labs", "abs"},
		{"-std=c99", "abs", "ffs"},
		{"-std=gnu99", "ffs", "own"},
		{"-O2 -fexceptions", "abs", "own"},
	} {
		src := filepath.Join(t.TempDir(), "o.c")
		text := fmt.Sprintf("int abs(int), ffs(int), own(int); long labs(long);\n"+
			"_Static_assert(__builtin_has_attribute(%s, const), \"yes\");\n_Static_assert(!__builtin_has_attribute(%s, const), \"no\");\n", tt.yes, tt.no)
		if err := os.WriteFile(src, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		compilers := []string{driverBin(t)}
		if os.Getenv("GASTON_CHECK_GCC") != "" {
			compilers = append(compilers, "gcc")
		}
		for _, cc := range compilers {
			args := append(strings.Fields(tt.opts), "-w", "-c", "-o", os.DevNull, src)
			if out, err := exec.Command(cc, args...).CombinedOutput(); err != nil {
				t.Errorf("%s %s: %v\n%s", cc, tt.opts, err, out)
			}
		}
	}
}
