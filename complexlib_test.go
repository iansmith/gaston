package main

import (
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestComplexFunctions: the functions of <complex.h> in the default runtime,
// which are picolibc's, compiled by gaston. funcs.want is what the program
// prints when gcc compiled them (third-party/picolibc/complex-reference.sh);
// the test cannot repeat that, since picolibc's sources are not in the tree.
func TestComplexFunctions(t *testing.T) {
	requireProgRunner(t)
	want, err := os.ReadFile("testdata/complex/funcs.want")
	if err != nil {
		t.Fatal(err)
	}
	if out := gastonOutput(t, []string{"testdata/musl_complex/funcs.c"}, "LFORMS"); out != string(want) {
		t.Error(firstDifference(out, string(want)))
	}
}

// TestTgmath: each macro of the built-in <tgmath.h> calls, for each type of
// argument, the function that gcc's program calls with glibc's <tgmath.h>,
// and its result has the same type. tgmath.want is what gcc's program prints;
// where the host has a gcc the test makes sure of that too.
func TestTgmath(t *testing.T) {
	requireProgRunner(t)
	srcs := []string{"testdata/complex/tgmath.c"}
	want, err := os.ReadFile("testdata/complex/tgmath.want")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("gcc"); err == nil && runsNatively() {
		if out := refOutput(t, srcs, "-fno-builtin"); out != string(want) {
			t.Errorf("tgmath.want is not what gcc's program prints:\n%s", firstDifference(out, string(want)))
		}
	}
	for _, ld64 := range []bool{false, true} {
		func() {
			defer func(old bool) { useLongDouble64 = old }(useLongDouble64)
			useLongDouble64 = ld64
			if out := gastonOutput(t, srcs); out != string(want) {
				t.Errorf("-mlong-double-64 %v: %s", ld64, firstDifference(out, string(want)))
			}
		}()
	}
}

// TestTgmathErrors: an argument that gcc's <tgmath.h> rejects is an error.
// gcc says "no matching function for type-generic call" for the first two and
// "invalid type of argument 1 of type-generic function" for the others.
func TestTgmathErrors(t *testing.T) {
	const pre = "#include <tgmath.h>\nfloat _Complex fc; float x; char *p; struct s { int a; } s;\n"
	checkRejected(t, []rejectedProgram{
		{pre + "int f(void) { return fmax(fc, x) != 0; }", "'__tgmath_real_function_with_complex_argument' expects 0 args, got 2"},
		{pre + "int f(void) { return ceil(fc) != 0; }", "'__tgmath_real_function_with_complex_argument' expects 0 args, got 1"},
		{pre + "double f(void) { return cos(p); }", "invalid operands of +: a pointer and a floating-point value"},
		{pre + "double f(void) { return creal(s); }", "operand of + is a struct or union, not a scalar"},
		{pre + "double f(void) { return pow(x, p); }", "invalid operands of +: a pointer and a floating-point value"},
	})
}

// tgmathMissing are the functions that a macro of <tgmath.h> selects and
// libgastonc.a does not have: picolibc's sources define them only where long
// double is binary64 or has a libm of its own (libm/ld), and the archive is
// built with neither. frexpl is in the built-in <math.h>; the nexttoward
// functions are not.
var tgmathMissing = []string{"frexpl", "nexttoward", "nexttowardf", "nexttowardl"}

// TestTgmathFunctions: every function that a macro of the built-in <tgmath.h>
// can select is declared by the built-in <math.h> or <complex.h> and defined
// in libgastonc.a, except tgmathMissing.
func TestTgmathFunctions(t *testing.T) {
	_, defined, err := archiveRead(buildLibgastonc(t))
	if err != nil {
		t.Fatal(err)
	}
	declared := builtinHeaders["math.h"] + builtinHeaders["complex.h"]
	uses := regexp.MustCompile(`(?m)^#define \w+\([^)]*\) __tg_(both|cplx|real)\(__tg_\d\([^)]*\), (\w+)(?:, (\w+))?\)\(`)
	n := 0
	for _, m := range uses.FindAllStringSubmatch(builtinHeaders["tgmath.h"], -1) {
		for _, family := range m[2:] {
			if family == "" {
				continue
			}
			for _, suffix := range []string{"", "f", "l"} {
				name := family + suffix
				n++
				missing := slices.Contains(tgmathMissing, name)
				_, inArchive := defined[name]
				isDeclared := regexp.MustCompile(`[ *]` + name + `\(`).MatchString(declared)
				switch {
				case missing && inArchive:
					t.Errorf("%s is in libgastonc.a: take it out of tgmathMissing", name)
				case !missing && !inArchive:
					t.Errorf("%s is not in libgastonc.a", name)
				case !isDeclared && !strings.HasPrefix(name, "nexttoward"):
					t.Errorf("%s is not declared by the built-in <math.h> or <complex.h>", name)
				}
			}
		}
	}
	// 17 macros of a real and a complex family, 5 of a complex one, 38 of a
	// real one.
	if want := (17*2 + 5 + 38) * 3; n != want {
		t.Errorf("%d functions found in <tgmath.h>, want %d", n, want)
	}
}

// TestTgmathHeaderFile: libc/tgmath.h, which a program built with picolibc's
// own headers and -nostdinc reads (cmd/conformance), is the built-in header.
func TestTgmathHeaderFile(t *testing.T) {
	text, err := os.ReadFile("libc/tgmath.h")
	if err != nil {
		t.Fatal(err)
	}
	if string(text) != builtinHeaders["tgmath.h"] {
		t.Error("libc/tgmath.h is not the built-in <tgmath.h>")
	}
}
