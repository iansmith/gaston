package main

import "testing"

// TestComplexIntErrors: what gcc 13 rejects of the complex types with integer
// parts. Each line was given to "gcc -std=gnu11 -fsyntax-only", which has an
// error for it.
func TestComplexIntErrors(t *testing.T) {
	checkRejected(t, []rejectedProgram{
		{"_Complex _Bool x;", "invalid combination of type specifiers"},
		{"enum e { A }; _Complex enum e x;", "two or more data types"},
		{"typedef int T; T _Complex x;", "two or more data types"},
		{"struct s { _Complex int z : 3; };", "bit-field 'z' has invalid type"},
		{"_Complex long long long x;", "invalid combination of type specifiers"},
		{"_Complex signed unsigned x;", "invalid combination of type specifiers"},
		{"_Complex short long x;", "invalid combination of type specifiers"},
		{"_Complex char int x;", "invalid combination of type specifiers"},
		// A constant has the imaginary suffix once.
		{"int a = sizeof 2Ij;", `invalid suffix "Ij" on integer constant`},
		{"int a = sizeof 2ii;", `invalid suffix "ii" on integer constant`},
		{"int a = sizeof 2iLi;", `invalid suffix "iLi" on integer constant`},
		{"int a = sizeof 2lul;", `invalid suffix "lul" on integer constant`},
		{"int a = sizeof 2.0ii;", `invalid suffix "ii" on floating constant`},
		{"int a = sizeof 2.0ij;", `invalid suffix "ij" on floating constant`},

		{"_Complex int z; int f(void) { return z < z; }", "invalid operands of <: a complex value and a complex value"},
		{"_Complex int z; int f(void) { return z >= 1; }", "invalid operands of >=: a complex value and an integer"},
		{"int f(void) { return 2i > 1; }", "invalid operands of >"},
		{"_Complex int z; void f(void) { z = z % z; }", "invalid operands of %"},
		{"_Complex int z; void f(void) { z = z % 2; }", "invalid operands of %"},
		{"_Complex int z; void f(void) { z = 5 % z; }", "invalid operands of %: an integer and a complex value"},
		{"_Complex int z; void f(void) { z = z << 1; }", "invalid operands of <<"},
		{"_Complex int z; void f(void) { z = 1 << z; }", "invalid operands of <<"},
		{"_Complex int z; void f(void) { z <<= 1; }", "invalid operands of <<"},
		{"_Complex int z; void f(void) { z >>= 1; }", "invalid operands of >>"},
		{"_Complex int z; void f(void) { z %= 2; }", "invalid operands of %"},
		{"_Complex int z; void f(void) { z = z & 1; }", "invalid operands of &"},
		{"_Complex int z; void f(void) { z = z | z; }", "invalid operands of |"},
		{"_Complex int z; void f(void) { z = z ^ z; }", "invalid operands of ^"},
		{"_Complex int z; void f(void) { z &= 1; }", "invalid operands of &"},
		{"_Complex int z; int f(void) { switch (z) { case 0: return 1; } return 0; }", "switch quantity is a complex value, not an integer"},
		{"_Complex int z; int a[10]; int f(void) { return a[z]; }", "array subscript is a complex value, not an integer"},
		{"_Complex int z; int *p; void f(void) { p + z; }", "invalid operands of +: a pointer and a complex value"},
		{"_Complex int z; int *p; void f(void) { p += z; }", "invalid operands of +: a pointer and a complex value"},
		{"_Complex int z; int *p; void f(void) { p = p - z; }", "invalid operands of -: a pointer and a complex value"},
		{"_Complex int z; void *p; void f(void) { p = (void*)z; }", "cast: a complex value cannot be converted to a pointer"},
		{"_Complex int z; void *p; void f(void) { z = (_Complex int)p; }", "cast: a pointer used where a complex value was expected"},
		{"_Complex int z; void *p; void f(void) { z = p; }", "assignment: a pointer used where a complex value was expected"},
		{"_Complex int z; void *p; void f(void) { p = z; }", "assignment: a complex value cannot be converted to a pointer"},
		{"_Complex int z; int f(void) { return z == (void*)0; }", "invalid operands of ==: a complex value and a pointer"},
		{"_Complex int z; void f(void) { *z; }", "cannot dereference non-pointer"},
		{"_Complex int z; void f(void) { z.x = 1; }", "has no field 'x'"},
		{"_Complex int z; void f(void) { goto *z; }", "computed goto of something other than a pointer"},
		{"_Complex int z; void f(void) { int *p = &__real__ (z + 1); }", "lvalue required"},
		{"_Complex int z = __builtin_complex(1, 2);", "'__builtin_complex' operand not of real binary floating-point type"},

		// A complex constant is not an integer constant expression, whatever
		// its imaginary part.
		{"char a[2i];", "not an integer constant expression: it is a complex expression"},
		{"char a[2 + 0i];", "not an integer constant expression: it is a complex expression"},
		{"char a[2.0i];", "not an integer constant expression: it is a complex expression"},
		{"enum { A = 2i };", "not an integer constant expression"},
		{"enum { A = 3 + 0i };", "not an integer constant expression"},
		{"struct s { int n : 2 + 0i; };", "not an integer constant expression"},
		{"_Alignas(8 + 0i) char c;", "not an integer constant expression"},
		{"int x __attribute__((aligned(8 + 0i)));", "not an integer constant expression"},
		{"_Static_assert(1 + 0i, \"x\");", "not an integer constant expression"},
		{"int a[3] = { [1 + 0i] = 2 };", "not an integer constant expression"},
		{"int f(int n) { switch (n) { case 2i: return 1; } return 0; }", "case label is not an integer constant expression"},
		{"int f(int n) { switch (n) { case 1 + 0i: return 1; } return 0; }", "case label is not an integer constant expression"},

		// Not constants: a division by zero, and what is not a constant at all.
		{"_Complex int z = (3 + 4i) / (0 + 0i);", "initializer must be a constant"},
		{"_Complex int z = (30 + 40i) / 0;", "initializer must be a constant"},
		{"_Complex int z = 5 / (0 + 0i);", "initializer must be a constant"},
		{"_Complex int z; _Complex int w = z;", "initializer must be a constant"},
		{"int n = (2i, 3);", "initializer must be a constant"},

		{"_Complex int z; void f(void) { int a[_Generic(z, _Complex unsigned: 1, _Complex long: 2)]; }", "not compatible with any association"},
		{"int a = _Generic(1, _Complex int: 1, int _Complex: 2, default: 3);", "two compatible types"},
	})
}

// TestComplexIntUnsupported: the one use that gcc accepts and gaston does
// not. A bit-field of 33 to 63 bits has, in gcc, a type of that width, and
// with a complex operand of narrower parts the operation is done in a complex
// type of that width, which only such an expression has.
func TestComplexIntUnsupported(t *testing.T) {
	const bf = "struct bf { long w : 40; } b; _Complex int z; "
	const msg = "complex arithmetic of _Complex int with a bit-field of 40 bits is not supported"
	checkRejected(t, []rejectedProgram{
		{bf + "void f(void) { z = z + b.w; }", msg},
		{bf + "void f(void) { z += b.w; }", msg},
		{bf + "int f(void) { return z == b.w; }", msg},
		{bf + "void f(void) { z = 1 ? z : b.w; }", msg},
	})
	checkAccepted(t, []string{
		// The complex operand is as wide or has floating parts, the bit-field
		// promotes to int, or there is no operation.
		"struct bf { long w : 40; } b; _Complex long z; _Complex float c; void f(void) { z = z + b.w; c = c * b.w; z = b.w; }",
		"struct bf { unsigned w : 3; long v : 32; } b; _Complex int z; void f(void) { z = z + b.w; z = z * b.v; z = b.v; }",
		"struct bf { long w : 40; } b; _Complex int z; void f(void) { z = b.w; z = z + (long)b.w; }",
	})
}

// TestComplexIntAccepted: declarations, constants and constant expressions
// that gcc 13 accepts; an array of size -1 would be an error.
func TestComplexIntAccepted(t *testing.T) {
	checkAccepted(t, []string{
		"int _Complex x; unsigned _Complex y; _Complex char c; __complex__ int z; _Complex signed char sc; short _Complex unsigned us;",
		"_Complex long l; long _Complex long ll; unsigned long long _Complex ull; _Complex __int128 w; _Complex unsigned __int128 uw;",
		"const volatile unsigned long _Complex long z;",
		"_Alignas(16) _Complex char z;",
		"typedef _Complex int CI; CI z = 2i; const CI w = 3;",
		"int a = sizeof 2i; int b = sizeof 2jL; int c = sizeof 2uli; int d = sizeof 0x2i; int e = sizeof 2Ju; int f = sizeof 2llI;",
		"int a[sizeof(2i) == 8 && sizeof(2lli) == 16 && sizeof(2jL) == 16 && sizeof(2ui) == 8 && sizeof(_Complex short) == 4 ? 1 : -1];",
		"int a[sizeof(_Complex char) == 2 && _Alignof(_Complex char) == 1 && sizeof(_Complex __int128) == 32 && _Alignof(_Complex __int128) == 16 ? 1 : -1];",
		"int a[_Generic(2i, _Complex int: 1, default: -1)]; int b[_Generic(2ui, _Complex unsigned: 1, default: -1)]; int c[_Generic(2ill, _Complex long long: 1, default: -1)];",
		"int a[_Generic((char)1 + 1i, _Complex int: 1, default: -1)]; int b[_Generic(1.0f + 1i, _Complex float: 1, default: -1)]; int c[_Generic(1i + 1.0, _Complex double: 1, default: -1)];",
		"_Complex char c; _Complex short s; int a[_Generic(c + c, _Complex char: 1, default: -1)]; int b[_Generic(c + s, _Complex short: 1, default: -1)]; int d[_Generic(c + (char)1, _Complex int: 1, default: -1)];",
		"int a = _Generic(1, _Complex long: 1, _Complex long long: 2, default: 3);",
		"int a = _Generic(1, _Complex char: 1, _Complex signed char: 2, _Complex unsigned char: 3, default: 3);",
		"int a[(1 + 2i == 1 + 2.0i) ? 1 : -1]; int b[(2i != 2) ? 1 : -1]; int c[(int)((7 + 3i) / (2 - 5i)) == 0 ? 1 : -1];",
		"char a[2i == 2i]; char b[(int)2i + 1]; char c[__real__ (2 + 3i)]; char d[__imag__ (2 + 3i)];",
		"enum e { A = (int)(2 + 3i), B = __imag__ 3i, C = !2i, D = 2i && 1, E = (2i ? 3 : 4) }; int a[A == 2 && B == 3 && C == 0 && D == 1 && E == 3 ? 1 : -1];",
		"int n = 2 + 3i; int m = (_Bool)(2 + 3i); int k = !2i; int j = 2i ? 3 : 4;",
		"_Complex int z = 2i * 2i; _Complex int w = (7 + 3i) / (2 - 5i);",
		"_Complex int f(_Complex char c) { return c; }",
		"_Complex int z; void f(void) { z++; --z; z += 1; z = ~z; z = -z; z = +z; if (z) ; z = z ? z : 1; z = !z; z = z && z || z; while (z) for (; z;) do ; while (z); }",
		"_Complex int z; __typeof__(z) w; __typeof__(__real__ z) *p = (int *)0; __typeof__(z + 1L) v;",
		"struct s { _Complex unsigned z; } v = { 1 + 2i }; _Complex unsigned w[2] = { [1] = 3i };",
		"_Complex int z; void f(void) { _Complex int *p = &z; int *q = &__imag__ z; *q = 1; __real__ *p = 2; }",
		"_Complex char z; void f(_Complex short *p, ...) { __builtin_va_list ap; __builtin_va_start(ap, p); *p = __builtin_va_arg(ap, _Complex short); z = __builtin_va_arg(ap, _Complex char); __builtin_va_end(ap); }",
	})
}
