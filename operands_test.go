package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

const operandDecls = `struct s { int a; int arr[3]; unsigned b : 3; } st, *sp;
struct inc; extern struct inc xi, xj; struct inc *ip; struct inc hi(void);
union u { int a; double d; };
struct s hs(void); void hv(void); int hf(int); int (*fp)(int);
int i, *p, arr[3]; double d; long double ld; void *v; enum { E };
`

// TestOperandErrors: want is the error of the statement, "" for valid code.
// Without a check, most of these made the code generator panic. The error must
// be on the line of the statement. With GASTON_CHECK_GCC set, gcc must agree on
// which statements are errors.
func TestOperandErrors(t *testing.T) {
	for _, tt := range []struct{ stmt, want string }{
		// lvalues
		{"(i + 1) = 2;", "lvalue required as left operand of assignment"},
		{"1 += 2;", "lvalue required as left operand of assignment"},
		{"hf(1) = 2;", "lvalue required as left operand of assignment"},
		{"(i ? i : i) = 2;", "lvalue required as left operand of assignment"},
		{"(i, i) = 2;", "lvalue required as left operand of assignment"},
		{"(i = 1) = 2;", "lvalue required as left operand of assignment"},
		{"E = 1;", "lvalue required as left operand of assignment"},
		{"hf = 0;", "lvalue required as left operand of assignment"},
		{"*fp = 0;", "lvalue required as left operand of assignment"},
		{"hs().a = 1;", "lvalue required as left operand of assignment"},
		{"hs() = st;", "lvalue required as left operand of assignment"},
		{"1++;", "lvalue required as increment operand"},
		{"--(i + 1);", "lvalue required as decrement operand"},
		{"&(i + 1);", "lvalue required as unary & operand"},
		{"&E;", "lvalue required as unary & operand"},
		{"&hs().a;", "lvalue required as unary & operand"},
		{"&sp->b;", "cannot take the address of bit-field 'b'"},
		{"arr = arr;", "assignment of an expression with array type"},
		{"arr++;", "increment of an expression with array type"},
		{"\"ab\" = 0;", "assignment of an expression with array type"},
		{"xi = xj;", "struct or union 'inc' is incomplete"},
		{"*v = 1;", "left operand of assignment: invalid use of void expression"},
		{"v[0] = 1;", "left operand of assignment: invalid use of void expression"},
		{"*(void *)p = i;", "left operand of assignment: invalid use of void expression"},
		{"hi();", "struct or union 'inc' is incomplete"},
		{"*fp; &*fp; &hf; &*hf; &arr; &\"ab\"; &hs().arr[1]; &(struct s){1}; hs().arr[1] = 2;", ""},
		{"sp->a = 1; st.arr[1]++; *p = 2; fp = hf; *&fp = *hf; (*sp).b--; (struct s){1}.a = 2;", ""},

		// arithmetic
		{"d % 2;", "invalid operands of %: a floating-point value and an integer"},
		{"ld % 2;", "invalid operands of %: a floating-point value and an integer"},
		{"i << d;", "invalid operands of <<: an integer and a floating-point value"},
		{"d >> 1;", "invalid operands of >>"},
		{"d & d;", "invalid operands of &"},
		{"d | 1;", "invalid operands of |"},
		{"d ^ 1;", "invalid operands of ^"},
		{"d %= 2;", "invalid operands of %"},
		{"d <<= 2;", "invalid operands of <<"},
		{"i |= d;", "invalid operands of |"},
		{"~d;", "invalid operand of unary ~: a floating-point value"},
		{"p * 2;", "invalid operands of *: a pointer and an integer"},
		{"2 / p;", "invalid operands of /"},
		{"p + p;", "invalid operands of +: a pointer and a pointer"},
		{"p + 1.5;", "invalid operands of +"},
		{"1 - p;", "invalid operands of -: an integer and a pointer"},
		{"p - 1.5;", "invalid operands of -"},
		{"p += 1.5;", "invalid operands of +"},
		{"p & 1;", "invalid operands of &"},
		{"p == 1.5;", "invalid operands of =="},
		{"-p;", "invalid operand of unary -: a pointer"},
		{"~p;", "invalid operand of unary ~: a pointer"},
		{"p + 1; 1 + p; p - 1; p - p; !p; !d; -d; +i; ~i; p < p; p && d; v + 1; p += 1; p -= 1; d *= i; i *= d;", ""},

		// integers and pointers
		{"arr[1.5];", "array subscript is a floating-point value, not an integer"},
		{"arr[p];", "array subscript is a pointer, not an integer"},
		{"arr[st];", "array subscript is a struct or union, not a scalar"},
		{"switch (d) { default: ; }", "switch quantity is a floating-point value, not an integer"},
		{"switch (p) { default: ; }", "switch quantity is a pointer, not an integer"},
		{"goto *d;", "computed goto of something other than a pointer"},
		{"goto *i;", "computed goto of something other than a pointer"},
		{"goto *st;", "computed goto of something other than a pointer"},
		{"1[arr]; arr[E]; arr['a' - 'a']; arr[(_Bool)1]; goto *v;", ""},

		// casts
		{"(struct s)1;", "cast to a struct type"},
		{"(struct s)v;", "cast to a struct type"},
		{"(double)p;", "cast of a pointer to a floating-point value"},
		{"(int *)d;", "cast of a floating-point value to a pointer"},
		{"(void)st; (void)d; (long)p; (int *)i; (double)i;", ""},

		// sizes
		{"int x[1L << 62];", "size of array 'x' is too large"},
		{"struct { char a[1L << 62], b[1L << 62]; } x;", "larger than any object"},
		{"sizeof(int[1L << 40]);", ""},
	} {
		src := operandDecls + "void f(void) {\n" + tt.stmt + "\n}\n"
		got := compileError(t, src)
		if (tt.want == "") != (got == "") || !strings.Contains(got, tt.want) {
			t.Errorf("%s\n\tgot %q, want %q", tt.stmt, got, tt.want)
		}
		at := fmt.Sprintf("test.c:%d: ", 2+strings.Count(operandDecls, "\n"))
		if strings.HasPrefix(got, "test.c:") && !strings.HasPrefix(got, at) { // the parser's have no position here
			t.Errorf("%s\n\tgot %q, want it at %s", tt.stmt, got, at)
		}
		if os.Getenv("GASTON_CHECK_GCC") != "" {
			checkGCCAccepts(t, src, tt.stmt, tt.want == "")
		}
	}
}

// TestLateErrorPositions: errors that are found after the semantic check name
// the line of the source, too.
func TestLateErrorPositions(t *testing.T) {
	for _, tt := range []struct{ src, want string }{
		{"int f(void) __asm__(\"g\");\nint h(void) __asm__(\"g\");\nint f(void) { return 1; }\nint h(void) { return 2; }\nint i;\n",
			"test.c:4: asm label: 'g' is defined twice"},
		{"int a __asm__(\"g\") = 1;\nint b __asm__(\"g\") = 2;\nint i;\n", "test.c:2: asm label: 'g' is defined twice"},
	} {
		func() {
			defer func() {
				if err, ok := recover().(layoutError); !ok || err.Error() != tt.want {
					t.Errorf("%s\n\tgot %v, want %s", tt.src, err, tt.want)
				}
			}()
			compileError(t, tt.src)
		}()
	}
	l := newLexer("struct s x;\nint i;\nint j;\n", "test.c")
	if yyParse(l); l.errors != 1 || l.line != 1 {
		t.Errorf("incomplete type: %d errors, on line %d", l.errors, l.line)
	}
}
