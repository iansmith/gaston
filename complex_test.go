package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// complexTests are the programs of testdata/complex. gcc wrote <name>.want from
// the same source (mkwant.sh), and the test repeats that where it can.
var complexTests = []string{
	"types",     // spellings, sizes, layout, the types of expressions
	"ops",       // parts, conversions, operators and assignments
	"static",    // initializers of static objects
	"arith",     // + - * / == over zeros, infinities and NaNs in each part
	"nanorder",  // the order of the operands of a real and a complex one
	"header",    // <complex.h> of the default runtime: I, CMPLX
	"partquals", // parts without the object's qualifiers; excess initializers; addresses of parts

	// Integer parts (GNU C): see complexint.go.
	"int",       // spellings, sizes, the types of expressions, conversions, operators
	"intarith",  // + - * / == over values that wrap, in each of the thirteen part types
	"intdiv",    // the divisors that gcc knows to have no real part
	"intstatic", // initializers of static objects
	"intstatic128",
	"intatomic", // _Atomic ones: compound assignments
	"deadarm",   // a conditional expression with a constant condition compiles one arm
}

func TestComplex(t *testing.T) {
	for _, name := range complexTests {
		t.Run(name, func(t *testing.T) {
			checkGccProgram(t, "testdata/complex/"+name+".want", "testdata/complex/io.c", "testdata/complex/"+name+".c")
		})
	}
}

// TestComplexLongDouble64: under -mlong-double-64 long double _Complex is two
// doubles. gcc has no such mode on AArch64; ld64.want is what it prints for the
// program with double in the place of long double.
func TestComplexLongDouble64(t *testing.T) {
	requireProgRunner(t)
	srcs := []string{"testdata/complex/io.c", "testdata/complex/ld64.c"}
	want, err := os.ReadFile("testdata/complex/ld64.want")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("gcc"); err == nil && runsNatively() {
		if out := refOutput(t, srcs, "-DLD=double"); out != string(want) {
			t.Errorf("ld64.want is not what gcc's program prints:\n%s", firstDifference(out, string(want)))
		}
	}
	defer func(old bool) { useLongDouble64 = old }(useLongDouble64)
	useLongDouble64 = true
	if out := gastonOutput(t, srcs); out != string(want) {
		t.Error(firstDifference(out, string(want)))
	}
}

// foldSource returns a program whose static objects are initialized with every
// sum, difference, product and quotient of two complex constants, and of a
// complex and a real one, with parts taken from vals. It prints their bits.
func foldSource(vals []string) string {
	lit := func(v string, float bool) string {
		f := ""
		if float {
			f = "f"
		}
		neg := strings.HasPrefix(v, "-")
		switch strings.TrimPrefix(v, "-") {
		case "inf":
			v = "__builtin_inf" + f + "()"
		case "nan":
			v = "__builtin_nan" + f + `("")`
		case "nanp":
			v = "__builtin_nan" + f + `("0x1234")`
		default:
			return v + f
		}
		if neg {
			v = "-" + v
		}
		return v
	}
	var b strings.Builder
	b.WriteString(`void putl(long v);
void putx(unsigned long v);
void puts_(const char *s);
void nl(void);
#define C(a, b) __builtin_complex(a, b)
`)
	ops := []struct{ op, name string }{{"*", "mul"}, {"/", "div"}, {"+", "add"}, {"-", "sub"}}
	for _, float := range []bool{false, true} {
		typ := "double"
		if float {
			typ = "float"
		}
		for _, o := range ops {
			fmt.Fprintf(&b, "static const %s _Complex %c%s[] = {\n", typ, typ[0], o.name)
			for _, a := range vals {
				for _, bb := range vals {
					for _, c := range vals {
						for _, d := range vals {
							fmt.Fprintf(&b, "C(%s, %s) %s C(%s, %s),\n", lit(a, float), lit(bb, float), o.op, lit(c, float), lit(d, float))
						}
					}
				}
			}
			b.WriteString("};\n")
			fmt.Fprintf(&b, "static const %s _Complex %cr%s[] = {\n", typ, typ[0], o.name)
			for _, a := range vals {
				for _, bb := range vals {
					for _, c := range vals {
						z := "C(" + lit(a, float) + ", " + lit(bb, float) + ")"
						fmt.Fprintf(&b, "%s %s %s, %s %s %s,\n", z, o.op, lit(c, float), lit(c, float), o.op, z)
					}
				}
			}
			b.WriteString("};\n")
		}
	}
	b.WriteString(`
#define OUT(name, type, bits) \
static void name(const char *what, const type _Complex *z, int n) \
{ \
	union { type v; bits u; } re, im; \
	int i; \
	puts_(what); \
	nl(); \
	for (i = 0; i < n; i = i + 1) { \
		re.v = __real__ z[i]; \
		im.v = __imag__ z[i]; \
		putx(re.u); \
		putx(im.u); \
		putl(i); \
	} \
}
OUT(outd, double, unsigned long)
OUT(outf, float, unsigned)
#define N(a) (int)(sizeof(a) / sizeof(a[0]))

int main(void)
{
`)
	for _, t := range []string{"d", "f"} {
		for _, o := range ops {
			fmt.Fprintf(&b, "\tout%s(\"%s%s\", %s%s, N(%s%s));\n", t, t, o.name, t, o.name, t, o.name)
			fmt.Fprintf(&b, "\tout%s(\"%sr%s\", %sr%s, N(%sr%s));\n", t, t, o.name, t, o.name, t, o.name)
		}
	}
	b.WriteString("\treturn 0;\n}\n")
	return b.String()
}

// TestComplexFold: a complex constant expression in a static initializer has
// the value gcc folds it to, over two tables of operands: one of zeros,
// infinities and NaNs, one of numbers whose results round, overflow and
// underflow.
func TestComplexFold(t *testing.T) {
	requireInterop(t)
	requireProgRunner(t)
	for name, vals := range map[string][]string{
		"special": {"0.0", "-0.0", "1.5", "-2.25", "inf", "-inf", "nan", "-nan", "nanp"},
		"finite":  {"0.0", "0.1", "-1e-30", "1e30", "1e-45", "3e38", "0x1p-1074", "1e308", "-7.0"},
	} {
		t.Run(name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "fold.c")
			if err := os.WriteFile(src, []byte(foldSource(vals)), 0o644); err != nil {
				t.Fatal(err)
			}
			srcs := []string{"testdata/complex/io.c", src}
			want := refOutput(t, srcs)
			if got := gastonOutput(t, srcs); got != want {
				t.Error(firstDifference(got, want))
			}
		})
	}
}

// TestComplexErrors: what gcc rejects of complex operands, and the two things
// that gcc has and gaston has not: complex integer types and _Imaginary.
func TestComplexErrors(t *testing.T) {
	for _, src := range []string{"double _Complex z; float _Complex *p = &z;", "double _Complex z; double (*p)[2] = &z;"} {
		if got := complaint(t, src); !strings.Contains(got, "warning: initialization of incompatible pointer types") {
			t.Errorf("%s\n\tgot %q", src, got)
		}
	}
	checkRejected(t, []rejectedProgram{
		{"_Imaginary double x;", "_Imaginary types are not supported"},
		{"double _Imaginary x;", "_Imaginary types are not supported"},
		{"_Complex float _Complex z;", "invalid combination of type specifiers"},
		{"_Complex void v;", "invalid combination of type specifiers"},
		{"typedef double D; D _Complex z;", "two or more data types"},
		{"struct s { double _Complex z : 3; };", "bit-field 'z' has invalid type"},

		{"double _Complex z; int f(void) { return z < z; }", "invalid operands of <: a complex value and a complex value"},
		{"double _Complex z; int f(void) { return z >= 1; }", "invalid operands of >=: a complex value and an integer"},
		{"double _Complex z; void f(void) { z = z % z; }", "invalid operands of %"},
		{"double _Complex z; void f(void) { z <<= 1; }", "invalid operands of <<"},
		{"double _Complex z; void f(void) { z %= 2; }", "invalid operands of %"},
		{"double _Complex z; void f(void) { z = z & 1; }", "invalid operands of &"},
		{"double _Complex z; void f(void) { z = z | z; }", "invalid operands of |"},
		{"double _Complex z; struct s { int a; } v; void f(void) { z + v; }", "invalid operands of +: a complex value and a struct or union"},
		{"double _Complex z; int *p; void f(void) { p + z; }", "invalid operands of +: a pointer and a complex value"},
		{"double _Complex z; int *p; void f(void) { p += z; }", "invalid operands of +: a pointer and a complex value"},
		{"double _Complex z; int f(void) { return z == (void*)0; }", "invalid operands of ==: a complex value and a pointer"},
		{"int *p; void f(void) { p = ~p; }", "invalid operand of unary ~: a pointer"},
		{"struct s { int a; } v; double f(void) { return __real__ v; }", "invalid operand of __real__: a struct or union"},
		{"int *p; double f(void) { return __imag__ p; }", "invalid operand of __imag__: a pointer"},
		{"int x; void f(void) { __imag__ x = 1; }", "lvalue required"},
		{"void f(void) { __real__ 5 = 1; }", "lvalue required"},
		{"double _Complex z; void f(void) { double *p = &__real__ (z + 1); }", "lvalue required"},
		{"double _Complex z; void f(void) { *z; }", "cannot dereference non-pointer"},
		{"double _Complex z; void f(void) { goto *z; }", "computed goto of something other than a pointer"},
		{"double _Complex z; int f(void) { switch (z) { case 0: return 1; } return 0; }", "switch quantity is a complex value, not an integer"},
		{"double _Complex z; int a[10]; int f(void) { return a[z]; }", "array subscript is a complex value, not an integer"},

		{"double _Complex z; void *p; void f(void) { p = (void*)z; }", "cast: a complex value cannot be converted to a pointer"},
		{"double _Complex z; void *p; void f(void) { z = (double _Complex)p; }", "cast: a pointer used where a complex value was expected"},
		{"double _Complex z; void *p; void f(void) { z = p; }", "assignment: a pointer used where a complex value was expected"},
		{"double _Complex z; void *p; void f(void) { p = z; }", "assignment: a complex value cannot be converted to a pointer"},
		{"double _Complex z; struct s { int a; } v; void f(void) { z = v; }", "a struct or union used where a complex value was expected"},
		{"double _Complex z; struct s { int a; } v; void f(void) { v = z; }", "a complex value cannot be converted to a struct or union"},
		{"double _Complex z; struct s { int a; } v; void f(void) { z = (double _Complex)v; }", "cast: a struct or union used where a complex value was expected"},
		{"double _Complex g(double _Complex); double f(int *p) { return g(p); }", "'g' arg 1: a pointer used where a complex value was expected"},
		{"double _Complex f(int c, double _Complex z, char *p) { return c ? z : p; }", "a pointer used where a complex value was expected"},
		{"const double _Complex z = 1; void f(void) { z = 2; }", "assignment of read-only variable 'z'"},
		{"double _Complex z; double _Complex w = z;", "initializer must be a constant"},
		{"double _Complex z; int a[_Generic(z, float _Complex: 1, long double _Complex: 2)];", "not compatible with any association"},
		{"int a = _Generic(1, double _Complex: 1, _Complex double: 2, default: 3);", "two compatible types"},

		{"double _Complex z = __builtin_complex(1.0, 2.0f);", "'__builtin_complex' operands of different types"},
		{"double _Complex z = __builtin_complex(1, 2);", "'__builtin_complex' operand not of real binary floating-point type"},
		{"double _Complex z = __builtin_complex(1.0);", "'__builtin_complex' expects 2 args, got 1"},
		// The members of the struct that holds a complex value have no name
		// that a program can write.
		{"double _Complex z; void f(void) { z.x = 1; }", "has no field 'x'"},
		{"double _Complex z; double f(void) { return z.__real__; }", "syntax error"},
		{"struct __real__ { int a; };", "syntax error"},
	})
}

// TestComplexAccepted: the declarations that gaston rejected while it had no
// complex types, and uses of them in constant expressions.
func TestComplexAccepted(t *testing.T) {
	checkAccepted(t, []string{
		"int a = sizeof(float _Complex);",
		"_Complex double z;",
		"double __complex__ z;",
		"typedef float _Complex C;",
		"double f(double _Complex z);",
		"double f(double *p) { return __real__ *p; }",
		"double f(double *p) { return __imag__ *p; }",
		"int a = sizeof 1.0fi;",
		"int a = sizeof 1.0if;",
		"int a = sizeof 1.0i;",
		"int a = sizeof 2.0j;",
		"int a = sizeof 2.0iL;",
		"typedef char a[sizeof(double _Complex) == 16 && _Alignof(float _Complex) == 4 ? 1 : -1];",
		"double _Complex z; float _Complex w; void f(void) { int a[sizeof(z+w) == 16 ? 1 : -1]; int b[sizeof(w + 1) == 8 ? 1 : -1]; int c[sizeof(w+1.0) == 16 ? 1 : -1]; }",
		"int a[_Generic(1.0f + 1.0i, double _Complex: 1, float _Complex: -1, default: -1)];",
		"int a[_Generic((char)1 + 1.0fi, double _Complex: -1, float _Complex: 1, default: -1)];",
		"int a[_Generic(1.0L + 1.0fi, long double _Complex: 1, default: -1)];",
		complexGeneric,
		"enum e { A = (int)(1.0 + 2.0i) }; int a[A == 1 ? 1 : -1];",
		"int a[(1.0 + 2.0i == 1.0 + 2.0fi) ? 1 : -1];",
		"void f(double _Complex z) { if (z) while (z) for (;z;) do {} while (z); }",
		"double _Complex z; void f(void) { z = -z + +z - ~z; z = z ? z : 1; z = 1 ? 2 : z; }",
	})
}

// complexGeneric: _Generic tells the six floating types apart, and long long,
// a type of its own, is an integer like the others next to a complex operand.
const complexGeneric = "float _Complex a; double _Complex b; long double _Complex c; long long ll; unsigned long long ull;\n" +
	"#define K(e) _Generic((e), float: 1, double: 2, long double: 3, float _Complex: 4, double _Complex: 5, long double _Complex: 6)\n" +
	"#define A(n, e, k) int a##n[K(e) == k ? 1 : -1]\n" +
	"A(1, a, 4); A(2, b, 5); A(3, c, 6); A(4, a + b, 5); A(5, c * a, 6); A(6, __real__ a, 1); A(7, __imag__ c, 3);\n" +
	"A(8, a + ll, 4); A(9, ull - b, 5); A(10, 1LL * 1.0fi, 4); A(11, c / ll, 6); A(12, ll + 1.0i, 5); A(13, 1 ? ll : a, 4);\n" +
	"A(14, __real__ b + ll, 2); A(15, a + 1.0L, 6); A(16, b + 1.0L, 6); A(17, 1.0L * 1.0fi, 6); A(18, 1 ? 1.0L : b, 6);\n" +
	"int p[_Generic(&c, double _Complex *: -1, long double _Complex *: 1)];"

// TestComplexGenericLongDouble64: the same under -mlong-double-64, where
// long double _Complex has the representation of double _Complex.
func TestComplexGenericLongDouble64(t *testing.T) {
	defer func(old bool) { useLongDouble64 = old }(useLongDouble64)
	useLongDouble64 = true
	checkAccepted(t, []string{complexGeneric})
}

// TestComplexOldPrograms: two programs from the time when _Complex was dropped
// and then rejected. gcc accepts both; they print the real parts.
func TestComplexOldPrograms(t *testing.T) {
	requireProgRunner(t)
	for name, want := range map[string]string{
		"complex_qualifier":   "2\n3\n4\n5\n6\n",
		"complex_macro_alias": "2\n",
	} {
		if got := gastonOutput(t, []string{"testdata/" + name + ".c"}); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}
