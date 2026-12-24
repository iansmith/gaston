package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
)

const gnuExtDecls = `struct s { int a; unsigned bf : 3; } sv; union u { int a; double d; } uv;
int arr[3], iv, *ip; double dv; void vf(void); int f(int); typedef int T;
`

// TestCondOmittedMismatch: "x ?: y" is "x ? x : y" for the types as well. gcc
// 13 on this host warns "pointer/integer type mismatch in conditional
// expression", which gcc 14 made an error.
func TestCondOmittedMismatch(t *testing.T) {
	for _, stmt := range []string{"iv ?: ip;", "ip ?: iv;", "ip ?: 1;"} {
		got := compileError(t, gnuExtDecls+"void test(void) {\n"+stmt+"\n}\n")
		if !strings.Contains(got, "pointer/integer type mismatch in conditional expression") {
			t.Errorf("%s\n\tgot %q", stmt, got)
		}
	}
}

// TestGNUExtensionErrors: want is the error of the statement, "" for valid
// code. With GASTON_CHECK_GCC set, gcc must agree on which statements are
// errors.
func TestGNUExtensionErrors(t *testing.T) {
	for _, tt := range []struct{ stmt, want string }{
		// x ?: y
		{"sv ?: 1;", "condition is a struct or union, not a scalar"},
		{"iv ?: sv;", "operands of ?: are a scalar and a struct or union"},
		{"vf() ?: 1;", "condition is void, not a scalar"},
		{"(iv ?: iv) = 1;", "lvalue required as left operand of assignment"},
		{"&(iv ?: iv);", "lvalue required as unary & operand"},
		{"iv ?: vf(); ip ?: 0; ip ?: ip; iv ? : 2; int a[(0 ?: 3) == 3 ? 1 : -1];", ""},
		{"_Static_assert(sizeof(*((void *)0 ?: ip)) == 4 && sizeof(iv ?: 1L) == 8, \"\");", ""},

		// __auto_type
		{"__auto_type x;", "'__auto_type' requires an initialized data declaration"},
		{"__auto_type;", "'__auto_type' requires an initialized data declaration"},
		{"typedef __auto_type T2;", "'__auto_type' requires an initialized data declaration"},
		{"sizeof(__auto_type);", "'__auto_type' requires an initialized data declaration"},
		{"(__auto_type)1;", "'__auto_type' requires an initialized data declaration"},
		{"struct { __auto_type m; } z;", "'__auto_type' requires an initialized data declaration"},
		{"void g(__auto_type p);", "'__auto_type' requires an initialized data declaration"},
		{"__auto_type x = 1, y = 2;", "'__auto_type' may only be used with a single declarator"},
		{"__auto_type *p = arr;", "'__auto_type' requires a plain identifier as declarator"},
		{"__auto_type a[] = {1};", "'__auto_type' requires a plain identifier as declarator"},
		{"__auto_type f2(void);", "'__auto_type' requires a plain identifier as declarator"},
		{"__auto_type x = {1};", "'__auto_type' requires an initializer that is an expression"},
		{"__auto_type x = sv.bf;", "'__auto_type' used with a bit-field initializer"},
		{"__auto_type x = vf();", "variable 'x' declared void"},
		{"__auto_type int x = 1;", "two or more data types in declaration specifiers"},
		{"__auto_type x = x;", "undefined variable 'x'"},
		{"__auto_type x = 1; int x;", "redeclaration of 'x'"},
		{"const __auto_type x = 1; x = 2;", "assignment of read-only variable 'x'"},
		{"const __auto_type p = arr; p = 0;", "assignment of read-only variable 'p'"},
		{"const int c = 1; __auto_type x = c; x = 2; const __auto_type p = arr; *p = 0;", ""},
		{"int x = 5; { __auto_type x = x; _Static_assert(sizeof x == 4, \"\"); }", ""},
		{"long x = 5; { __auto_type x = (char)x; _Static_assert(sizeof x == 1, \"\"); }", ""},
		{"__auto_type x = f; x = 0; __auto_type y = arr; y = 0; __auto_type T = 1; T++;", ""},
		{"__auto_type x = sv; x.a = 1; __auto_type y = (sv.bf + 0); __auto_type z = \"abc\";", ""},

		// builtins
		{"__builtin_types_compatible_p(int);", "syntax error"},
		{"__builtin_types_compatible_p(int, 5);", "syntax error"},
		{"__builtin_types_compatible_p(int, typeof(nonesuch));", "undefined variable 'nonesuch'"},
		{"_Static_assert(__builtin_types_compatible_p(typeof(arr), int[3]) && !__builtin_types_compatible_p(typeof(ip), int[3]), \"\");", ""},
		{"__builtin_expect(sv, 0);", "a struct or union cannot be converted to a scalar"},
		{"__builtin_expect(iv);", "'__builtin_expect' expects 2 args, got 1"},
		{"__builtin_expect_with_probability(iv, 1);", "'__builtin_expect_with_probability' expects 3 args, got 2"},
		{"__builtin_expect(dv, 0); __builtin_expect(iv, dv); __builtin_expect_with_probability(iv, 1, 0.5);", ""},
		{"int a[__builtin_expect(2, iv)]; _Static_assert(sizeof a == 8 && sizeof __builtin_expect('a', 0) == 8, \"\");", ""},
		{"__builtin_object_size(ip);", "'__builtin_object_size' expects 2 args"},
		{"__builtin_object_size(ip, 0, 1);", "'__builtin_object_size' expects 2 args"},
		{"__builtin_object_size(nonesuch, 0);", "undefined variable 'nonesuch'"},
		{"__builtin_object_size(sv, 0);", "'__builtin_object_size': the first argument is not a pointer"},
		{"__builtin_object_size(dv, 0);", "'__builtin_object_size': the first argument is not a pointer"},
		{"__builtin_object_size(arr, 1); __builtin_object_size(&sv, 3); __builtin_object_size(\"abc\", 2.0);", ""},
		{"_Static_assert(sizeof __builtin_object_size(ip, 0) == 8 && sizeof __builtin_dynamic_object_size(ip, 0) == 8, \"\");", ""},
		// __builtin_object_size is not a constant expression: gcc answers it
		// when the translation unit is complete
		{"_Static_assert(__builtin_object_size(arr, 0) == 12, \"\");", "not an integer constant expression"},
		{"__builtin_choose_expr(__builtin_object_size(arr, 0), 1, 2);", "'__builtin_choose_expr': the first argument is not a constant"},
		{"static int x = __builtin_object_size(arr, 0);", "initializer must be a constant"},
		{"static int x = __builtin_object_size(ip, 2);", "initializer must be a constant"},
		{"static int *p = &arr[__builtin_object_size(arr, 3) - 12];", "initializer must be a constant"},
		{"struct { int b : __builtin_object_size(arr, 0); } z;", "not an integer constant expression"},
		{"int x[13] = { [__builtin_object_size(arr, 0)] = 1 };", "not an integer constant expression"},
		{"_Alignas(__builtin_object_size(arr, 0) - 4) int x;", "not an integer constant expression"},
		{"enum { E = __builtin_object_size(arr, 0) };", "not an integer constant expression"},
		{"switch (iv) { case __builtin_object_size(arr, 0): ; }", "case label is not an integer constant expression"},
		{"static int a[__builtin_object_size(arr, 0)];", "size of static array 'a' is not constant"},
		{"int a[__builtin_object_size(arr, 0)]; iv = sizeof(char[__builtin_object_size(arr, 1)]); static int y = 0 ? __builtin_object_size(arr, 0) : 1;", ""},
		{"static int z = sizeof(__builtin_object_size(arr, 0)); void *q = (void *)(__builtin_object_size(arr, 0) - 12);", ""},
		{"__typeof__(__builtin_object_size(arr, 0)) x = 1; iv = _Generic(__builtin_object_size(arr, 0), unsigned long: 1);", ""},
		{"iv = __builtin_constant_p(__builtin_object_size(arr, 0)) ? 1 : 2; iv = ({ __builtin_object_size(&sv, 0); });", ""},
		{"__builtin_assume_aligned(ip);", "'__builtin_assume_aligned' expects at least 2 args, got 1"},
		{"__builtin_assume_aligned(ip, 8, 0, 1);", "'__builtin_assume_aligned' expects 2 or 3 args, got 4"},
		{"__builtin_assume_aligned(sv, 8);", "a struct or union cannot be converted to a scalar"},
		{"int *q = __builtin_assume_aligned(ip, 8); char *c = __builtin_assume_aligned(arr, 16, iv);", ""},
		{"__builtin_sadd_overflow(iv, iv);", "'__builtin_sadd_overflow' expects 3 args, got 2"},
		{"__builtin_add_overflow_p(iv, iv);", "'__builtin_add_overflow_p' expects 3 args, got 2"},
		{"__builtin_mul_overflow_p(sv, iv, iv);", "a struct or union cannot be converted to a scalar"},
		{"long l; unsigned long long ull; __builtin_smull_overflow(iv, 2, &l); __builtin_usubll_overflow(iv, 2, &ull);", ""},
		{"_Static_assert(__builtin_add_overflow_p(100, 100, (signed char)0) && !__builtin_add_overflow_p(1, 2, sv.bf), \"\");", ""},
		{"_Static_assert(sizeof __builtin_add_overflow(iv, iv, ip) == 1 && sizeof __builtin_sub_overflow_p(iv, iv, iv) == 1, \"\");", ""},
		{"enum { E = __builtin_clz(iv) };", "not an integer constant expression"},
		{"static int s = __builtin_popcount(iv);", "initializer must be a constant"},
		{"enum { E = __builtin_popcount(1, 2) };", "'__builtin_popcount' expects 1 args, got 2"},
		{"enum { E = __builtin_clz(1) }; static int s = __builtin_ffs(0) + __builtin_bswap32(0); int a[__builtin_parityl(7)];", ""},
		{"__builtin_choose_expr(1, iv, nonesuch);", "undefined variable 'nonesuch'"},
		{"__builtin_choose_expr(0, nonesuch, iv);", "undefined variable 'nonesuch'"},
		{"__builtin_choose_expr(__builtin_types_compatible_p(typeof(iv), struct s), iv.a, iv);", "field access on non-struct expression"},
		{"__builtin_choose_expr(1, iv, 5 = iv);", "lvalue required as left operand of assignment"},
		{"__builtin_choose_expr(1, iv, f(1)); __builtin_choose_expr(0, vf(), iv); __builtin_choose_expr(1, iv, sv) = 2;", ""},
		{"__builtin_choose_expr(1, iv, ({ int t = iv; t; })); __builtin_choose_expr(0, ({ int t = iv; t; }), iv);", ""},

		// typeof(expression) as the type of a member
		{"struct { __typeof__(f) m; } x;", "member 'm' declared as a function"},
		{"struct { __typeof__(vf()) m; } x;", "member 'm' has incomplete type: it is void"},
		{"struct { __typeof__(nonesuch) m; } x;", "undefined variable 'nonesuch'"},
		{"struct { __typeof__(dv) m : 3; } x;", "bit-field 'm' has invalid type"},
		{"struct { __int128 m : 3; } x;", "a bit-field of a 128-bit type is a GNU extension that gaston does not support"},
		{"typedef unsigned int u128 __attribute__((mode(TI))); struct { u128 : 100; } x;", "a bit-field of a 128-bit type is a GNU extension that gaston does not support"},
		{"struct { __typeof__(iv) m : 33; } x;", "width of bit-field 'm' exceeds its type"},
		{"struct { const __typeof__(iv) a; } x; x.a = 1;", "assignment of read-only member 'a'"},
		{"struct { __typeof__(sv) s; } x; x.s = 1;", "assignment of a non-struct value to a struct"},
		{"struct t { int a; __typeof__(((struct t *)0)->a) b; } x;", "unknown struct"},
		{"struct { __typeof__(iv) a; __typeof__(sv) s; __typeof__(arr) r; __typeof__(f) *p; __typeof__(iv) b : 3, c[2], *d; __typeof__(*ip) e; } x = { 1, { 2 }, { 3 }, f, 1, { 4 }, &iv, 5 }; x.p(x.a);", ""},
		{"struct { _Alignas(16) __typeof__(iv) a; } x; _Static_assert(_Alignof(x) == 16 && sizeof x == 16, \"\");", ""},
		{"typedef struct { __typeof__(dv) d; __typeof__(iv++) n; } T2; T2 y; _Static_assert(sizeof y == 16 && _Generic(y.d, double: 1, default: 0), \"\");", ""},

		// constant expressions of the 128-bit types
		{"static __int128 a = (__int128)1 / 0;", "initializer must be a constant"},
		{"static unsigned __int128 a = (unsigned __int128)5 % (iv ? 0 : 0);", "initializer must be a constant"},
		{"static __int128 a = (__int128)1 << -1;", "initializer must be a constant"},
		{"static __int128 a = (__int128)&iv;", "initializer must be a constant"},
		{"struct { int b : (__int128)1 << 70; } s2;", "its value does not fit in 64 bits"},
		{"static int a[-(__int128)1];", "size of array 'a' is negative"},
		{"_Static_assert(((__int128)1 << 64) == 0, \"\");", "_Static_assert failed"},
		{"enum { E = (int)((unsigned __int128)1 << 70 >> 68) }; static int a[(__int128)3 + 1]; struct { int b : (__int128)2 * 3; } s2;", ""},
		{"switch (iv) { case (__int128)7 * 3: case -(__int128)1: ; } ip = ((__int128)1 << 64) - ((__int128)1 << 64); ip = (__int128)0;", ""},
		{"static __int128 v = ((__int128)1 << 64 | 2) * -3, w = ~(unsigned __int128)0 / 3 > 5 ? -(__int128)1 : 0;", ""},
		{"_Static_assert((unsigned __int128)-1 > 0 && -(__int128)1 < 0 && (__int128)-1 >> 100 == -1 && (unsigned __int128)-1 >> 127 == 1, \"\");", ""},

		// typeof of a bit-field
		{"__typeof__(sv.bf) x;", "'typeof' applied to a bit-field"},
		{"__typeof__((sv.bf)) x;", "'typeof' applied to a bit-field"},
		{"struct s *sp = &sv; sizeof(__typeof__(sp->bf));", "'typeof' applied to a bit-field"},
		{"(__typeof__(sv.bf))1;", "'typeof' applied to a bit-field"},
		{"_Alignof(__typeof__(sv.bf));", "'typeof' applied to a bit-field"},
		{"extern __typeof__(sv.bf) x;", "'typeof' applied to a bit-field"},
		{"struct { __typeof__(sv.bf) m; } x;", "'typeof' applied to a bit-field"},
		{"__builtin_types_compatible_p(__typeof__(sv.bf), int);", "'typeof' applied to a bit-field"},
		{"_Generic(1, __typeof__(sv.bf): 1, default: 2);", "'typeof' applied to a bit-field"},
		{"__typeof__(__typeof__(sv.bf)) x;", "'typeof' applied to a bit-field"},
		{"__typeof__(+sv.bf) a; __typeof__((0, sv.bf)) b; __typeof__(sv.bf = 1) c; __typeof__(iv ? sv.bf : sv.bf) d; __typeof__(sv.bf++) e; __typeof__(sv.a) g; __typeof__(sv.bf + 0) h;", ""},

		// typeof(expression) in the type of a parameter or of what a function returns
		{"void g(__typeof__(nonesuch) p);", "undefined variable 'nonesuch'"},
		{"__typeof__(nonesuch) h(void);", "undefined variable 'nonesuch'"},
		{"void g(__typeof__(sv.bf) p);", "'typeof' applied to a bit-field"},
		{"__typeof__(sv.bf) h(void);", "'typeof' applied to a bit-field"},
		{"__typeof__(f) g(void);", "'g' declared as function returning a function or an array"},
		{"__typeof__(arr) g(void);", "'g' declared as function returning a function or an array"},
		{"void g(__typeof__(iv) p); void g(long);", "conflicting types for 'g'"},
		{"__typeof__(dv) g(void); float g(void);", "conflicting types for 'g'"},
		{"const __typeof__(iv) *g(void); *g() = 1;", "assignment of read-only location"},
		{"int (*fp)(__typeof__(sv)); fp(1);", "argument 1: a scalar cannot be converted to a struct or union"},
		{"void g(__typeof__(iv) p, __typeof__(p) q); void g(int, int); __typeof__(dv) h(void); double h(void); __typeof__(f) *k(void); k()(1);", ""},
		{"void g(__typeof__(arr) p, __typeof__(f) q); void g(int *, int (*)(int)); int loc; long l(__typeof__(loc) p); _Static_assert(sizeof l(1) == 8, \"\");", ""},
		{"_Static_assert(sizeof (*(__typeof__(iv) (*)(__typeof__(dv)))0)(1) == 4 && sizeof(__typeof__(dv)(*)(int)) == 8, \"\");", ""},
		{"struct { __typeof__(iv) (*cb)(__typeof__(dv)); } m; _Static_assert(sizeof m.cb(1) == 4, \"\"); typedef __typeof__(dv) F(__typeof__(iv)); F *fp; _Static_assert(sizeof fp(1) == 8, \"\");", ""},

		// two addresses in a constant expression
		{"static long d = (long)&iv + (long)&iv;", "initializer must be a constant"},
		{"static long d = (long)&iv * (long)&iv;", "initializer must be a constant"},
		{"static long d = (long)&iv << (long)&iv;", "initializer must be a constant"},
		{"static long d = (long)&arr[1] - (long)&iv;", "initializer must be a constant"},
		{"static long d = ((long)&iv | (long)&iv) + ((long)&iv ^ (long)&iv) + ((long)&arr[2] - (long)&arr[1]);", ""},

		// the distance between two labels
		{"static long d = (&&a - &&b) * 2; a: b: ;", "initializer must be a constant"},
		{"static long d = (&&a - &&b) >> 2; a: b: ;", "initializer must be a constant"},
		{"static long d = ~(&&a - &&b); a: b: ;", "initializer must be a constant"},
		{"static int d = &&a - &&b < 0; a: b: ;", "initializer must be a constant"},
		{"static int d = &&a < &&b; a: b: ;", "initializer must be a constant"},
		{"static long d = &&a - &&b == 4; a: b: ;", "initializer must be a constant"},
		{"static long d = (int *)&&a - (int *)&&b; a: b: ;", "initializer must be a constant"},
		{"static long d = (&&b - &&a) + (&&b - &&a); a: b: ;", "initializer must be a constant"},
		{"static double d = &&a - &&b; a: b: ;", "initializer must be a constant"},
		{"static _Bool d = &&a - &&b; a: b: ;", "initializer must be a constant"},
		{"static __int128 d = &&a - &&b; a: b: ;", "initializer must be a constant"},
		{"static void *d = (void *)(&&a - &&b); a: b: ;", "initializer must be a constant"},
		{"static long d = &&a - (void *)f; a: ;", "initializer must be a constant"},
		{"static int d = (int)(long)&&a; a: ;", "initializer must be a constant"},
		{"static int d[] = { &&a - &&b, &&b - &&a, &&a - &&a }; static char c = &&a - &&b; static long l = (&&a - &&b) + (&&b - &&a) + 1, m = -(&&a - &&b); a: b: ;", ""},
		{"static int d = &&a - &&b ? 1 : 2, e = &&a != &&b, g = !(&&a - &&b); static void *p = &&a + (&&b - &&a); a: b: ;", ""},

		// a cast to a union
		{"(union u)1L;", "cast to union type from type not present in union"},
		{"(union u)1.5f;", "cast to union type from type not present in union"},
		{"(union u)arr;", "cast to union type from type not present in union"},
		{"(union u)ip;", "cast to union type from type not present in union"},
		{"(union u)sv;", "cast to union type from type not present in union"},
		{"(union u)vf();", "cast to union type from type not present in union"},
		{"(union u)(char)1;", "cast to union type from type not present in union"},
		{"union { struct { int i; }; int b : 5; long l; } x; (__typeof__(x))1;", "cast to union type from type not present in union"},
		{"&(union u)iv;", "lvalue required as unary & operand"},
		{"((union u)iv).a = 1;", "lvalue required as left operand of assignment"},
		{"((union u)iv).a++;", "lvalue required as increment operand"},
		{"static union u x = (union u)iv;", "initializer must be a constant"},
		{"(struct s)iv;", "cast to a struct type"},
		{"union u x = (union u)iv, y = (union u)dv, z = (const union u)1; static union u w = (union u)2.5; x = (union u)uv; (void)((union u)iv).a; sizeof((union u)dv);", ""},
		{"const int ci = 1; union u x = (union u)ci, y = iv ? (union u)iv : (union u)dv; union u *p = &(union u){ 1 }; (void)_Generic((union u)iv, union u: 1);", ""},

		// a switch on a 128-bit value
		{"__int128 w = iv; switch (w) { case 1: case (__int128)1: ; }", "duplicate case value 1"},
		{"__int128 w = iv; switch (w) { case (__int128)1 << 64: case ((__int128)1 << 65) / 2: ; }", "duplicate case value 18446744073709551616"},
		{"__int128 w = iv; switch (w) { case 0xffffffffffffffffUL: case -1L: case -1: ; }", "duplicate case value -1"},
		{"unsigned __int128 w = iv; switch (w) { case -1: case ~(unsigned __int128)0: ; }", "duplicate case value 340282366920938463463374607431768211455"},
		{"__int128 w = iv; switch (w) { case iv: ; }", "case label is not an integer constant expression"},
		{"switch (iv) { case (__int128)1 << 32: case ((__int128)1 << 64) + ((__int128)1 << 32): ; }", "duplicate case value 0"},
		{"unsigned __int128 w = iv; switch (w) { case -1: case 0xffffffffffffffffUL: case (__int128)1 << 64: case 1: ; }", ""},

		// [first ... last] = value
		{"int a[4] = { [2 ... 1] = 1 };", "empty index range in initializer"},
		{"int a[] = { [3 ... 1] = 1 };", "empty index range in initializer"},
		{"int a[4] = { [1 ... 4] = 1 };", "array index range [1 ... 4] out of bounds (size 4)"},
		{"int a[4] = { [4 ... 5] = 1 };", "array index 4 out of bounds (size 4)"},
		{"int a[4] = { [-1 ... 2] = 1 };", "array index -1 out of bounds (size 4)"},
		{"int a[2][2] = { [0 ... 1][0 ... 2] = 5 };", "array index range [0 ... 2] out of bounds (size 2)"},
		{"int a[4] = { [0 ... iv] = 1 };", "not an integer constant expression"},
		{"int a[4] = { [0 ... 1.5] = 1 };", "not an integer constant expression"},
		{"int a[4] = { [0 ... ] = 1 };", "syntax error"},
		{"int a[4] = { [ ... 2] = 1 };", "syntax error"},
		{"int a[4] = { [0...2] = 1 };", "too many decimal points in number"}, // "0...2" is one preprocessing number
		{"struct s s2 = { [0 ... 1] = 1 };", "index designator '[0]' used in struct initializer"},
		{"int a[4] = { [0 ... 2][0] = 5 };", "designator in initializer for a scalar"},
		{"struct s a[2] = { [0 ... 1].nonesuch = 5 };", "struct has no field 'nonesuch'"},
		{"static int b[4] = { [0 ... 3] = iv };", "initializer must be a constant"},
		{"int a[2][2] = { [0 ... 1] = { iv, 2 } };", "array initialized from non-constant array expression"},
		{"struct { int a[2]; } s2[2] = { [0 ... 1].a = { iv, 2 } };", "array initialized from non-constant array expression"},
		{"int a[2][2] = { [0 ... 1] = (int[2]){ 4, 5 } };", "array initialized from non-constant array expression"},
		{"int a[4] = { [1 ... 1] = 1 }; int b[2][2] = { [0 ... 1] = 5 }; int c[4] = { [0 ... 1ULL] = 1, ['\\0' ... 2] = 1 }; int d[4] = { [0 ...2] = 5 };", ""},
		{"int a[1][2] = { [0 ... 0] = { iv, 2 } }; struct { int a[2]; } s2[2] = { [0 ... 1] = { { iv, 2 } } };", ""},
		{"int b[2][2] = { [0 ... 1] = { 1, 2 }, [0][0] = iv }; int c[2][3] = { [0 ... 1] = iv }; int d[] = { [2 ... 4] = iv, 1 };", ""},
		{"_Static_assert(sizeof((int[]){ [2 ... 4] = 1, 2 }) == 6 * sizeof(int) && sizeof((char[]){ [0 ... 9] = 1, [2 ... 3] = 2 }) == 10, \"\");", ""},

		// &*p and typeof(*p) where *p has an incomplete type
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); struct inc *q = &ip2[0];", "pointer arithmetic or access: struct or union"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); struct inc *q = &*(ip2 + 1);", "pointer arithmetic or access: struct or union"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); *ip2;", "pointer arithmetic or access: struct or union"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); (void)*ip2;", "pointer arithmetic or access: struct or union"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); *ip2 = *ip2;", "pointer arithmetic or access: struct or union"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); int *q = &(*ip2).a;", "pointer arithmetic or access: struct or union"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); sizeof *ip2;", "pointer arithmetic or access: struct or union"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); _Alignof(*ip2);", "pointer arithmetic or access: struct or union"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); struct inc *q = (&*ip2) + 0;", "pointer arithmetic or access: struct or union"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); struct inc *q = &(0, *ip2);", "pointer arithmetic or access: struct or union"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); struct inc *q = &(1 ? *ip2 : *ip2);", "pointer arithmetic or access: struct or union"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); __typeof__(*ip2) x;", "undefined struct"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); struct w { __typeof__(*ip2) m; } x;", "member 'm' has incomplete type: undefined struct"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); typedef __typeof__(*ip2) T2; T2 x;", "undefined struct"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); sizeof(__typeof__(*ip2));", "sizeof: struct or union"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); vf2(*ip2);", "pointer arithmetic or access: struct or union"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); sizeof *pa;", "sizeof: array type has no known size"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); _Alignof(*pa);", "_Alignof of an incomplete type: the array size is missing"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); _Alignof(__typeof__(*pa));", "_Alignof of an incomplete type: the array size is missing"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); __typeof__(*pa) x;", "local 'x': array type has no known size"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); *pa = 0;", "assignment of an expression with array type"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); int (*pb)[] = pa + 1;", "pointer arithmetic or access: array type has no known size"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); int (*pb)[] = &pa[0];", "pointer arithmetic or access: array type has no known size"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); int *q = pa[1];", "pointer arithmetic or access: array type has no known size"},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); struct inc *q = &*ip2, *r = &(*(ip2)), **qq = &q; q = &**qq; q = &*&*q; q = 1 ? &*q : 0; q = &*q ?: r; vf2(&*q);", ""},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); __typeof__(*ip2) *q = ip2; __typeof__(&*ip2) r = q; typedef __typeof__(*ip2) T2; T2 *s = q;", ""},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); struct w { __typeof__(*ip2) *m; } x; __typeof__(*ip2) f2(void); void f3(__typeof__(*ip2) *); _Static_assert(sizeof(&*ip2) == 8, \"\");", ""},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); int (*pb)[] = &*pa, *q = *pa, k = (*pa)[1] + **pa + sizeof(**pa), (*pc)[3] = &*pa; q = &(*pa)[2]; *pa; (void)*pa;", ""},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); __typeof__(*pa) *pb = pa; __typeof__(**pa) k = 1; __typeof__(*pa) x = { 1, 2 }; _Static_assert(sizeof x == 8, \"\");", ""},
		{"struct inc; struct inc *ip2; int (*pa)[]; void vf2(); static __typeof__(*pa) x;", "local 'x': array type has no known size"},

		// attributes in the declaration of a for statement
		{"for (int a __attribute__((aligned(16))) = 0, b = 1; a < b; a++) { _Static_assert(_Alignof(a) == 16 && _Alignof(b) == 4, \"\"); }", ""},
		{"for (__attribute__((aligned(16))) int a = 0, b = 1; a < b; a++) { _Static_assert(_Alignof(a) == 16 && _Alignof(b) == 16, \"\"); }", ""},
		{"for (int a __attribute__((unused, aligned(8))) __attribute__((deprecated)) = (1, 2), b = (3); a < b; a++) { _Static_assert(_Alignof(a) == 8 && _Alignof(b) == 4, \"\"); }", ""},
		{"for (int a = 0; a < 1; a++) ; for (int a __attribute__((aligned(8))) = 0; a < 1; a++) { _Static_assert(_Alignof(a) == 8, \"\"); }", ""},
		{"for (int a = ({ int t __attribute__((aligned(16))) = 1, u = 2; _Static_assert(_Alignof(u) == 4, \"\"); t + u; }), b __attribute__((aligned(8))) = 0; a < b; ) { _Static_assert(_Alignof(a) == 4 && _Alignof(b) == 8, \"\"); }", ""},
		{"int i = 0, j = 0; for (;; i++, j++) { break; } int x __attribute__((aligned(16))), y; _Static_assert(_Alignof(x) == 16 && _Alignof(y) == 4, \"\");", ""},
		{"int i, j; for (i = 0, j = 1; i < j; i++, j--) ; int x, y __attribute__((aligned(16))); _Static_assert(_Alignof(x) == 4 && _Alignof(y) == 16, \"\");", ""},
		{"for (int a __attribute__((aligned(3))) = 0; a; ) ;", "argument of attribute 'aligned' is not a power of two"},
		{"for (int a __attribute__((weak)) = 0; a; ) ;", "weak declaration of 'a' must be public"},
		{"for (int a __attribute__((alias(\"iv\"))) = 0; a; ) ;", "attribute 'alias' on 'a'"},
		{"for (int a = 0; a < f(1 __attribute__((aligned(8)))); a++) ;", "attribute 'aligned' is not supported here"},

		// an address in a bit-field of a static object
		{"static struct { int a : 3; long x : 40; int y; } e = { 1, (long)&iv, 5 };", "initializer element is not computable at load time: an address in the bit-field 'x'"},
		{"static struct { long x : 63; } e = { (long)&iv };", "not computable at load time"},
		{"static struct { int x : 32; } e = { (long)&iv };", "not computable at load time"},
		{"static struct { unsigned char c : 3; unsigned long x : 61; } e = { 1, (unsigned long)arr };", "not computable at load time"},
		{"static struct { long x : 40; } e = { (long)\"abc\" };", "not computable at load time"},
		{"static struct { long x : 40; } e = { (long)vf + 1 };", "not computable at load time"},
		{"static struct { long x : 40; } e = { (long)&arr[2] };", "not computable at load time"},
		{"static struct { long x : 40; } e = { .x = (long)&sv.a };", "not computable at load time"},
		{"static struct { long x : 40; } e[2] = { [0 ... 1] = { (long)&iv } };", "not computable at load time"},
		{"static union { long x : 40; int y; } e = { (long)&iv };", "not computable at load time"},
		{"static struct { struct { long x : 40; } in; } e = { { (long)&iv } };", "not computable at load time"},
		{"static struct { long x : 40; } e = { (long)&&lab }; lab:;", "not computable at load time"},
		{"static struct { long x : 64; int y; } e = { (long)&iv, 5 }; static struct { int a; unsigned long x : 64; } e2 = { 1, (unsigned long)arr + 4 };", ""},
		{"static struct { long x : 40; } e = { (long)(&arr[2] - &arr[0]) }; static struct { _Bool b : 1; unsigned u : 1; } e2 = { &iv, &iv != 0 };", ""},
		{"struct { long x : 40; } e = { (long)&iv }; e.x = (long)arr; static struct { long x : 64; } e2 = { (long)&&lab }; lab:;", ""},
		{"static struct { long x : 64; } e[2] = { [0 ... 1] = { (long)&iv } }; static union { long x : 64; int y; } e2 = { (long)&iv };", ""},

		// __attribute__((mode))
		{"float x __attribute__((mode(SI)));", "mode 'SI' applied to inappropriate type"},
		{"int x __attribute__((mode(SF)));", "mode 'SF' applied to inappropriate type"},
		{"int x __attribute__((mode(byte))), y __attribute__((mode(__DF__)));", "mode 'DF' applied to inappropriate type"},
		{"double __attribute__((mode(DC))) x;", "mode 'DC' applied to inappropriate type"},
		{"_Complex double x __attribute__((mode(DF)));", "mode 'DF' applied to inappropriate type"},
		{"_Complex int x __attribute__((mode(DI)));", "mode 'DI' applied to inappropriate type"},
		{"int x __attribute__((mode(CSI)));", "mode 'CSI' applied to inappropriate type"},
		{"_Bool x __attribute__((mode(QI)));", "mode 'QI' applied to inappropriate type"},
		{"struct s x __attribute__((mode(DI)));", "mode 'DI' applied to inappropriate type"},
		{"struct s2 { int a; } __attribute__((mode(DI)));", "mode 'DI' applied to inappropriate type"},
		{"union __attribute__((mode(DI))) u2 { int a; };", "mode 'DI' applied to inappropriate type"},
		{"int a[3] __attribute__((mode(QI)));", "mode 'QI' applied to inappropriate type"},
		{"int __attribute__((mode(QI))) x, a[3];", "mode 'QI' applied to inappropriate type"},
		{"int g(void) __attribute__((mode(DI)));", "mode 'DI' applied to inappropriate type"},
		{"int __attribute__((mode(DI))) g(void);", "mode 'DI' applied to inappropriate type"},
		{"typedef int F(void) __attribute__((mode(DI)));", "mode 'DI' applied to inappropriate type"},
		{"sizeof(void __attribute__((mode(QI))));", "mode 'QI' applied to inappropriate type"},
		{"int *p __attribute__((mode(QI)));", "invalid pointer mode 'QI'"},
		{"int __attribute__((mode(SI))) *p;", "invalid pointer mode 'SI'"},
		{"int *p __attribute__((mode(DF)));", "invalid pointer mode 'DF'"},
		{"void g(int __attribute__((mode(QI))) [3]);", "invalid pointer mode 'QI'"},
		{"void g(int h(void) __attribute__((mode(SI))));", "invalid pointer mode 'SI'"},
		{"enum e { A }; enum e x __attribute__((mode(SF)));", "cannot use mode 'SF' for enumerated types"},
		{"int x __attribute__((mode(FOO)));", "unknown machine mode 'FOO'"},
		{"int x __attribute__((mode(qi)));", "unknown machine mode 'qi'"},
		{"int x __attribute__((mode(XF)));", "unknown machine mode 'XF'"},
		{"int x __attribute__((mode(__DI)));", "unknown machine mode '__DI'"},
		{"int x __attribute__((mode(OI)));", "unable to emulate 'OI'"},
		{"int x __attribute__((mode(__CC__)));", "unable to emulate 'CC'"},
		{"int x __attribute__((mode));", "wrong number of arguments specified for 'mode' attribute"},
		{"int x __attribute__((mode()));", "wrong number of arguments specified for 'mode' attribute"},
		{"int x __attribute__((mode(DI, SI)));", "wrong number of arguments specified for 'mode' attribute"},
		{"int x __attribute__((mode(HF)));", "machine mode 'HF' is not supported"},
		{"int x __attribute__((mode(SD)));", "machine mode 'SD' is not supported"},
		{"struct { int __attribute__((mode(DI))) m : 40; } z;", "width of bit-field 'm' exceeds its type"},
		{"struct { int m __attribute__((mode(DI))) : 5; } z;", "syntax error"},
		{"extern int x __attribute__((mode(DI))); extern int x;", "conflicting types for 'x'"},
		{"enum e { A }; extern enum e __attribute__((mode(QI))) x; extern enum e __attribute__((mode(HI))) x;", "conflicting types for 'x'"},
		{"enum e { A }; enum f { B }; extern enum e __attribute__((mode(QI))) x; extern enum f __attribute__((mode(QI))) x;", "conflicting types for 'x'"},
		{"enum e { A }; extern enum e __attribute__((mode(SI))) x; extern enum e x;", "conflicting types for 'x'"},
		{"const int x __attribute__((mode(DI))) = 1; x = 2;", "assignment of read-only variable 'x'"},
		{"int x __attribute__((mode(DI))); _Static_assert(sizeof x == 8 && _Generic(x, long: 1, default: 0) && _Generic(x, long long: 0, default: 1), \"\");", ""},
		{"extern int x __attribute__((mode(DI))); extern long x; extern int __attribute__((__mode__(__word__))) x; extern int y __attribute__((mode(SI))); extern int y;", ""},
		{"int *p __attribute__((mode(DI))), *q __attribute__((mode(pointer))); void g(int __attribute__((mode(DI))) [3]); void (*h)(void) __attribute__((mode(word)));", ""},
		{"enum e { A }; extern enum e __attribute__((mode(QI))) x; extern enum e __attribute__((mode(QI))) x; _Static_assert(sizeof x == 1, \"\");", ""},
		{"int x __attribute__((mode(QI))) __attribute__((aligned(8))), y; _Static_assert(_Alignof(x) == 8 && sizeof x == 1 && _Alignof(y) == 4 && sizeof y == 4, \"\");", ""},
		{"struct { char c; int __attribute__((mode(QI))) a, b; unsigned __attribute__((mode(HI))) f : 12; } z; _Static_assert(sizeof z == 6, \"\");", ""},
	} {
		src := gnuExtDecls + "void test(void) {\n" + tt.stmt + "\n}\n"
		got := compileError(t, src)
		if (tt.want == "") != (got == "") || !strings.Contains(got, tt.want) {
			t.Errorf("%s\n\tgot %q, want %q", tt.stmt, got, tt.want)
		}
		if os.Getenv("GASTON_CHECK_GCC") != "" {
			checkGCCAccepts(t, src, tt.stmt, tt.want == "" || strings.Contains(tt.want, "that gaston does not support"))
		}
	}
}

// TestBitFieldAddressUnaligned: a bit-field of 64 bits that does not start at
// a byte cannot take an address either. gcc 13 reports it, and every 64-bit
// bit-field of a packed struct, when it writes the object ("invalid initial
// value for member 'x'"), so not with -fsyntax-only. A file-scope compound
// literal is a static object too.
func TestBitFieldAddressUnaligned(t *testing.T) {
	for _, tt := range []struct{ src, want string }{
		{"int g; static struct { char c : 3; long x : 64; } __attribute__((packed)) e = { 1, (long)&g };",
			"initializer element is not computable at load time: an address in the bit-field 'x'"},
		{"int g; struct s { long x : 40; }; struct s *p = &(struct s){ (long)&g };", "global 'p': initializer must be a constant"},
	} {
		if got := compileError(t, tt.src); !strings.Contains(got, tt.want) {
			t.Errorf("%s\n\tgot %q, want %q", tt.src, got, tt.want)
		}
	}
}

// TestModeAttributeLimits: gcc 13 accepts each of these. A mode that gaston
// has no type for, a bit-field wider than the mode's type, __auto_type in
// a mode, and an argument that is not a name (gcc warns and ignores the
// attribute) are errors here rather than a type of another width. (The mode
// of an enumerated type's own definition: TestEnumMode.)
func TestModeAttributeLimits(t *testing.T) {
	for _, tt := range []struct{ src, want string }{
		{"float x __attribute__((mode(HF)));", "machine mode 'HF' is not supported"},
		{"_Complex float x __attribute__((mode(HC)));", "machine mode 'HC' is not supported"},
		{"float x __attribute__((mode(SD)));", "machine mode 'SD' is not supported"},
		{"int x __attribute__((mode(V4SI)));", "machine mode 'V4SI' is not supported: gaston has no vector types"},
		{"struct s { int __attribute__((mode(QI))) m : 20; };", "width of bit-field 'm' exceeds its type"},
		{"struct s { int m : 9 __attribute__((mode(QI))); };", "width of bit-field 'm' exceeds its type"},
		{"struct s { int __attribute__((mode(TI))) m : 20; };", "member 'm' of 's': bit-field has a non-integer type"},
		{"void f(void) { __auto_type x __attribute__((mode(DI))) = 1; }", "attribute 'mode' with __auto_type is not supported"},
		{"int x __attribute__((mode(\"DI\")));", "argument of attribute 'mode' is not the name of a machine mode"},
		{"int x __attribute__((mode(1)));", "argument of attribute 'mode' is not the name of a machine mode"},
		{"int * __attribute__((mode(DI))) p;", "syntax error"},
	} {
		if got := compileError(t, tt.src); !strings.Contains(got, tt.want) {
			t.Errorf("%s\n\tgot %q, want %q", tt.src, got, tt.want)
		}
	}
}

// TestTypeofMemberLimits: gcc 13 accepts both. The first is a member of
// variable size, which GNU C has in a struct of a block and gaston has not
// ("int m[n];" as a member is rejected too); the second needs the function it
// is in while the struct is parsed.
func TestTypeofMemberLimits(t *testing.T) {
	for _, tt := range []struct{ stmt, want string }{
		{"int n = iv; int vla[n]; struct { __typeof__(vla) m; } x;", "member 'm' has a variably modified type"},
		{"int n = iv; int vla[n]; struct { __typeof__(&vla) m; } x;", "member 'm' has a variably modified type"},
		{"struct { __typeof__(({ int q = 1; q; })) m; } x;", "member 'm': a statement expression in typeof is not supported in the type of a member"},
	} {
		if got := compileError(t, gnuExtDecls+"void test(void) {\n"+tt.stmt+"\n}\n"); !strings.Contains(got, tt.want) {
			t.Errorf("%s\n\tgot %q, want %q", tt.stmt, got, tt.want)
		}
	}
}

// TestTypeofInFunctionTypes: typeof(expression) in the parameters and the
// return type of function definitions and file-scope declarations. want is the
// error, "" for valid code; with GASTON_CHECK_GCC set, gcc must agree on which
// are errors. The last row is the exception, which gcc 13 accepts: the
// statement expression needs the function it is in while the prototype is
// parsed.
func TestTypeofInFunctionTypes(t *testing.T) {
	rows := []struct{ src, want string }{
		{"void g(__typeof__(nonesuch) p) { }", "undefined variable 'nonesuch'"},
		{"void g(int a, __typeof__(a + nonesuch) p) { }", "undefined variable 'nonesuch'"},
		{"__typeof__(nonesuch) h(void) { }", "undefined variable 'nonesuch'"},
		{"void g(__typeof__(sv.bf) p) { }", "'typeof' applied to a bit-field"},
		{"void g(__typeof__(vf()) p) { }", "parameter has type void"},
		{"extern struct inc inc; void g(__typeof__(inc) p) { }", "parameter 'p' has incomplete type"},
		{"void g(__typeof__(({ 1; })) p);", "statement expression not allowed at file scope"},
		{"void g(__typeof__(iv) p) { } void g(long);", "conflicting types for 'g'"},
		{"const int civ; void g(__typeof__(civ) p) { p = 1; }", "assignment of read-only parameter 'p'"},
		{"void g(__typeof__(sv) p) { p.nonesuch = 1; }", "struct 's' has no field 'nonesuch'"},
		{"__typeof__(sv) g(void) { return 1; }", "return value"},
		{"long g(p) __typeof__(iv) p; { _Static_assert(sizeof p == 4, \"\"); return p; }", ""},
		{"extern struct inc inc; void g(__typeof__(inc) *p) { } __typeof__(inc) h(void); void k(__typeof__(inc) p);", ""},
		{"void g(int n, int a[n][n], __typeof__(*a) *b) { _Static_assert(sizeof b == 8, \"\"); } void h(__typeof__(vf()) *p) { }", ""},
		{"void t(void) { void g(__typeof__(({ 1; })) p); }", "'p': a statement expression in typeof is not supported in the type of a parameter or of a function"},
	}
	for i, tt := range rows {
		src := gnuExtDecls + tt.src + "\n"
		got := compileError(t, src)
		if (tt.want == "") != (got == "") || !strings.Contains(got, tt.want) {
			t.Errorf("%s\n\tgot %q, want %q", tt.src, got, tt.want)
		}
		if os.Getenv("GASTON_CHECK_GCC") != "" && i < len(rows)-1 {
			checkGCCAccepts(t, src, tt.src, tt.want == "")
		}
	}
}

// TestLabelDistanceLimits: constants with the distance between two labels
// that gcc 13 accepts and gaston does not. In the first three gcc drops the
// conversion: it stores the distance itself where C has the distance narrowed
// and widened again. The others need more than two labels, or a label and an
// object. The last one gcc rejects too, but only when it writes the object
// ("invalid initial value for member 'x'"), which the comparison with gcc in
// TestGNUExtensionErrors does not reach.
func TestLabelDistanceLimits(t *testing.T) {
	for _, stmt := range []string{
		"static long d = (long)(signed char)(&&a - &&b); a: b: ;",
		"static long d = (int)(&&a - &&b); a: b: ;",
		"static unsigned long d = (unsigned)(&&a - &&b); a: b: ;",
		"static long d = (long)&&a + (long)&&b - (long)&&b; a: b: ;",
		"static long d = &&a - &&b + (long)&iv; a: b: ;",
		"static long d = &&a - (void *)0; a: ;",
		"static struct { int x : 20; } d = { &&a - &&b }; a: b: ;",
	} {
		if got := compileError(t, gnuExtDecls+"void test(void) {\n"+stmt+"\n}\n"); !strings.Contains(got, "initializer must be a constant") {
			t.Errorf("%s\n\tgot %q", stmt, got)
		}
	}
}

// TestInt128ConstantLimits: what a 128-bit constant cannot be. gcc 13 on this
// host accepts both: the first with the warning "assignment to 'int *' from
// '__int128' makes pointer from integer without a cast" (an error in gcc 14;
// the value is not a null pointer constant, its lower half only is zero), the
// second by giving the enumeration a 128-bit type, which gaston does not have.
func TestInt128ConstantLimits(t *testing.T) {
	for _, tt := range []struct{ stmt, want string }{
		{"ip = (__int128)1 << 64;", "assignment of non-pointer to pointer type"},
		{"enum { E = (__int128)1 << 70 };", "not an integer constant expression: its value does not fit in 64 bits"},
		{"enum { E = (unsigned __int128)1 << 63 };", ""},
		{"enum { F = -((__int128)1 << 63) };", ""},
		{"enum { E = (unsigned __int128)1 << 63, F = -((__int128)1 << 63) };", "the values of the enumeration need a 128-bit type"},
	} {
		got := compileError(t, gnuExtDecls+"void test(void) {\n"+tt.stmt+"\n}\n")
		if (tt.want == "") != (got == "") || !strings.Contains(got, tt.want) {
			t.Errorf("%s\n\tgot %q, want %q", tt.stmt, got, tt.want)
		}
	}
}

// TestRangeDesignatorReports: what is wrong with the value of a range
// designator is reported once, not for each element. A range whose value
// has to be applied element by element has a limit, and a lower one if the
// elements cannot share what it makes; the other ranges are as long as the
// object can be. gcc is not asked about these: it needs seconds
// and gigabytes for the ranges it accepts, and more than there is for the
// largest.
func TestRangeDesignatorReports(t *testing.T) {
	for _, tt := range []struct{ stmt, want string }{
		{"int a[4] = { [0 ... 3] = nonesuch };", "test.c:4: undefined variable 'nonesuch'"},
		{"struct s a[4] = { [0 ... 3].a = nonesuch };", "test.c:4: undefined variable 'nonesuch'"},
		{"struct s a[4] = { [0 ... 3] = { nonesuch } };", "test.c:4: undefined variable 'nonesuch'"},
		{"int *a[4] = { [0 ... 3] = 5 };", "test.c:4: initialization of non-pointer to pointer type"},
		{"struct s a[4] = { [0 ... 3].a = ip };", "test.c:4: initialization of pointer to non-pointer type"},
		{"struct s a[4] = { [0 ... 3] = uv };", "test.c:4: scalar initialized from a struct"},
		{"int a[] = { [0 ... 0x7fffffffffffffff] = 1 };", "test.c:4: initializer: the type is larger than any object"},
		{"struct s a[] = { [0 ... 0x7fffffffffffffff].a = 1 };", "test.c:4: initializer: the type is larger than any object"},
		{"struct s a[] = { [0 ... 16777217].a = 1 };",
			"test.c:4: array index range [0 ... 16777217] is too large: its value is one that has to be applied to each of more than 16777216 elements"},
		{"static struct s a[16777218] = { [0 ... 16777217] = 1, 2 };",
			"test.c:4: array index range [0 ... 16777217] is too large: its value is one that has to be applied to each of more than 16777216 elements"},
		{"struct { int v[3]; } a[] = { [0 ... 1048577].v = { [0 ... 1] = 6 } };",
			"test.c:4: array index range [0 ... 1048577] is too large: its value is one that has to be applied to each of more than 1048576 elements"},
		{"struct s a[] = { [0 ... 1048577].a = iv, [7].bf = 1 }; static struct s b[1048578] = { [0 ... 1048577] = 1, 2 };", ""},
		{"static char a[4][1 << 21] = { [0 ... 1][0 ... (1 << 21) - 1] = 1 }; struct s b[1 << 21] = { [0 ... (1 << 21) - 1] = { iv, 2 } };", ""},
	} {
		if got := compileError(t, gnuExtDecls+"void test(void) {\n"+tt.stmt+"\n}\n"); got != tt.want {
			t.Errorf("%s\n\tgot %q, want %q", tt.stmt, got, tt.want)
		}
	}
}

// TestTypedOverflowPointer: the l and the ll forms of the typed overflow
// builtins store through pointers to different types, long and long long.
// gcc 13 on this host warns "passing argument 3 of '__builtin_smulll_overflow'
// from incompatible pointer type", which gcc 14 made an error.
func TestTypedOverflowPointer(t *testing.T) {
	for _, tt := range []struct{ stmt, name string }{
		{"long l; __builtin_smulll_overflow(iv, 2, &l);", "__builtin_smulll_overflow"},
		{"long long ll; __builtin_saddl_overflow(iv, 2, &ll);", "__builtin_saddl_overflow"},
		{"unsigned long ul; __builtin_uaddll_overflow(iv, 2, &ul);", "__builtin_uaddll_overflow"},
		{"unsigned long long ull; __builtin_usubl_overflow(iv, 2, &ull);", "__builtin_usubl_overflow"},
		{"unsigned u; __builtin_sadd_overflow(iv, 2, &u);", ""},
	} {
		got := compileError(t, gnuExtDecls+"void test(void) {\n"+tt.stmt+"\n}\n")
		want := "'" + tt.name + "' arg 3: passing of incompatible pointer types"
		if tt.name == "" {
			want = "" // the signedness alone is a warning with -pedantic
		}
		if (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("%s\n\tgot %q, want %q", tt.stmt, got, want)
		}
	}
}

// TestObjectSizeType: the last argument of __builtin_object_size is a constant
// from 0 to 3. gcc reports the others only when it generates code for the
// call, which -fsyntax-only does not do: on this host "gcc -O0 -c" says "last
// argument of '__builtin_object_size' is not integer constant between 0 and 3"
// for each of them when the result is used.
func TestObjectSizeType(t *testing.T) {
	for _, call := range []string{
		"__builtin_object_size(ip, 4)", "__builtin_object_size(ip, -1)", "__builtin_object_size(ip, iv)",
		"__builtin_dynamic_object_size(ip, 4)", "__builtin_dynamic_object_size(ip, iv)",
	} {
		got := compileError(t, gnuExtDecls+"unsigned long test(void) {\nreturn "+call+";\n}\n")
		if !strings.Contains(got, "the last argument is not an integer constant between 0 and 3") {
			t.Errorf("%s\n\tgot %q", call, got)
		}
	}
}

// compileWarnings is compileError that returns the warnings too.
func compileWarnings(t *testing.T, src string) (errText, warnings string) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = w
	errText = compileError(t, src)
	os.Stderr = stderr
	w.Close()
	out, _ := io.ReadAll(r)
	return errText, string(out)
}

// TestExpectPointerWarns: a pointer as the condition of __builtin_expect is
// accepted with the warning that gcc 13 gives.
func TestExpectPointerWarns(t *testing.T) {
	got, warnings := compileWarnings(t, gnuExtDecls+"int test(void) {\nif (__builtin_expect(ip, 1)) return 1;\nreturn __builtin_expect(iv, 0) != 0;\n}\n")
	want := "test.c:4: warning: passing argument 1 of '__builtin_expect' makes integer from pointer without a cast\n"
	if got != "" || warnings != want {
		t.Errorf("error %q, warnings %q, want %q", got, warnings, want)
	}
}

// TestBuiltinPrototypes: a library function called by its __builtin_ name has
// the prototype of the library, const included. gcc 13 on this host gives no
// diagnostic for the statements without one here, with -Wall -Wextra too, and
// "passing argument 1 of '__builtin_memcpy' discards 'const' qualifier from
// pointer target type" and "from incompatible pointer type" for the others
// (warnings both; gcc 14 made the second an error).
func TestBuiltinPrototypes(t *testing.T) {
	const decls = "const char *cs; const void *cv; const int *ci; const unsigned char *cu; char buf[8], *s; void *v; int *ip;\n"
	for _, tt := range []struct{ stmt, err, warning string }{
		{"__builtin_memcpy(buf, cv, 1); __builtin_memmove(buf, cs, 1); __builtin_memcmp(cv, ci, 1); __builtin_memchr(cu, 1, 1);", "", ""},
		{"__builtin_strlen(cs); __builtin_strcmp(cs, cs); __builtin_strncmp(cs, cs, 1); s = __builtin_strdup(cs);", "", ""},
		{"__builtin_strcpy(buf, cs); __builtin_strncpy(buf, cs, 1); __builtin_strcat(buf, cs); __builtin_strncat(v, cs, 1);", "", ""},
		{"s = __builtin_strchr(cs, 1); s = __builtin_strrchr(cs, 1); s = __builtin_strstr(cs, cs); v = __builtin_memchr(cv, 1, 1);", "", ""},
		{"__builtin_puts(cs); __builtin_printf(cs, cs); __builtin_fprintf(v, cs); __builtin_sprintf(buf, cs); __builtin_snprintf(buf, 8, cs);", "", ""},
		{"__builtin_prefetch(cs); __builtin_prefetch(ci, 0, 3); ci = __builtin_assume_aligned(ci, 4); v = __builtin_assume_aligned(cv, 8, 1);", "", ""},
		{"__builtin_memcpy(cv, buf, 1);", "", "test.c:3: warning: '__builtin_memcpy' arg 1: passing discards 'const' qualifier from pointer target type\n"},
		{"__builtin_strcpy(cs, buf);", "", "test.c:3: warning: '__builtin_strcpy' arg 1: passing discards 'const' qualifier from pointer target type\n"},
		{"__builtin_memset(cv, 0, 1);", "", "test.c:3: warning: '__builtin_memset' arg 1: passing discards 'const' qualifier from pointer target type\n"},
		{"__builtin_free(cs);", "", "test.c:3: warning: '__builtin_free' arg 1: passing discards 'const' qualifier from pointer target type\n"},
		{"__builtin_strlen(ip);", "test.c:3: '__builtin_strlen' arg 1: passing of incompatible pointer types", ""},
		{"__builtin_strcpy(ip, cs);", "test.c:3: '__builtin_strcpy' arg 1: passing of incompatible pointer types", ""},
		{"__builtin_memcpy(ip, ci, 4); __builtin_memset(ip, 0, 4); __builtin_memcmp(ip, cu, 4);", "", ""},
	} {
		err, warnings := compileWarnings(t, decls+"void test(void) {\n"+tt.stmt+"\n}\n")
		if err != tt.err || warnings != tt.warning {
			t.Errorf("%s\n\tgot error %q, warnings %q\n\twant error %q, warnings %q", tt.stmt, err, warnings, tt.err, tt.warning)
		}
	}
}

// TestBuiltinOwnPrototype: that prototype is the one of the __builtin_ name
// whatever the program declares under the name of the library function, which
// is another function then. gcc 13 on this host says "conflicting types for
// built-in function 'memcpy'; expected ..." at each of these declarations and
// gives the calls the diagnostics that are here, with the name that was
// called: "passing argument 1 of '__builtin_strlen' makes pointer from integer
// without a cast" (a warning there, an error in gcc 14), "too many arguments
// to function '__builtin_malloc'" (an error).
func TestBuiltinOwnPrototype(t *testing.T) {
	const decls = "const char *cs; const int *ci; char buf[8], *s; void *v; int *ip;"
	for _, tt := range []struct{ decl, stmt, err string }{
		{"char *memcpy(char *, const char *, int);", "__builtin_memcpy(ip, ci, 4);", ""},
		{"char *memcpy(char *, const char *, int);", "memcpy(ip, ci, 4);",
			"test.c:3: 'memcpy' arg 1: passing of incompatible pointer types\ntest.c:3: 'memcpy' arg 2: passing of incompatible pointer types"},
		{"int strlen(int);", "strlen(5); __builtin_strlen(cs);", ""},
		{"int strlen(int);", "__builtin_strlen(5);", "test.c:3: '__builtin_strlen' arg 1: passing of non-pointer to pointer type"},
		{"int strlen(int);", "strlen(cs);", "test.c:3: 'strlen' arg 1: passing of pointer to non-pointer type"},
		{"static int strlen(int x) { return x; }", "__builtin_strlen(cs); strlen(1);", ""},
		{"double abs(double);", "ip = __builtin_abs(1.5) ? ip : 0; s = (char *)0 + __builtin_abs(-2);", ""},
		{"void *malloc(int, int);", "v = __builtin_malloc(8); v = malloc(8, 1);", ""},
		{"void *malloc(int, int);", "v = __builtin_malloc(8, 1);", "test.c:3: '__builtin_malloc' expects 1 args, got 2"},
		{"int puts(int);", "__builtin_puts(cs); puts(1);", ""},
		{"double fabs(int, int);", "buf[0] = __builtin_fabs(1.5) + fabs(1, 2);", ""},
	} {
		err, warnings := compileWarnings(t, decls+" "+tt.decl+"\nvoid test(void) {\n"+tt.stmt+"\n}\n")
		// Each declaration is of another type than the built-in function's,
		// which is said once.
		if err != tt.err || builtinConflicts(warnings) != 1 {
			t.Errorf("%s %s\n\tgot error %q, warnings %q\n\twant error %q", tt.decl, tt.stmt, err, warnings, tt.err)
		}
	}

	// A call by the __builtin_ name does not declare the library function.
	err, warnings := compileWarnings(t, decls+"\nvoid test(void) {\n__builtin_memcpy(buf, cs, 1); memcpy(buf, cs, 1);\n__builtin_abs(1); abs(1);\n}\n")
	want := "test.c:3: warning: implicit declaration of function 'memcpy'\n" +
		"test.c:3: warning: incompatible implicit declaration of built-in function 'memcpy'\n" +
		"test.c:4: warning: implicit declaration of function 'abs'\n"
	if err != "" || warnings != want {
		t.Errorf("got error %q, warnings %q\n\twant warnings %q", err, warnings, want)
	}
}

// TestBuiltinAddress: the __builtin_ name of a library function may be used
// where it is not called, and has the type that gcc gives the function; the
// other built-in functions may only be called. gcc 13 on this host accepts the
// first group without a diagnostic and says for the others what is here: its
// "built-in function '__builtin_expect' must be directly called" and "lvalue
// required" are errors, "initialization of 'char * (*)(char *, const char *)'
// from pointer to '__builtin_memcpy' with incompatible type" is a warning
// there and an error in gcc 14.
func TestBuiltinAddress(t *testing.T) {
	for _, tt := range []struct{ src, err string }{
		{"void (*p)(void *, void *) = __builtin___clear_cache;", ""},
		{"void *(*p)(void *, const void *, unsigned long) = __builtin_memcpy; void *q = __builtin_memcpy, *r = &__builtin_memcpy;", ""},
		{"int (*p)(int) = &__builtin_abs; double (*q)(double) = __builtin_fabs; int (*r)(int) = __builtin_ffs;", ""},
		{"void *(*p)(unsigned long) = __builtin_malloc; void *(*q)(unsigned long) = __builtin_alloca;", ""},
		{"_Complex double (*p)(_Complex double) = __builtin_cexp; double (*q)(const char *) = __builtin_nan;", ""},
		{"void (*p)(void) = __builtin_abort; int (*q)(const char *, ...) = __builtin_printf; void (*r)(int) = __builtin_exit;", ""},
		{"int (*p)() = __builtin_isnan; int (*q)(double) = __builtin_isnan;", ""},
		{"double (*p)(double, double) = __builtin_copysign; double (*q)(double, double, double) = __builtin_fma;", ""},
		{"double abs(double); int (*p)(int) = __builtin_abs;", ""},
		{"int n = sizeof(__builtin_memcpy) + _Alignof(__builtin_memcpy); __typeof__(__builtin_memcpy) *p;", ""},
		{"__typeof__(__builtin_strlen) mylen; unsigned long (*p)(const char *) = mylen;", ""},
		{"int n = __builtin_memcpy == 0, m = __builtin_memcpy != __builtin_memmove; long l = (long)__builtin_memcpy;", ""},
		{"static void *tab[] = { __builtin_memcpy, __builtin_strlen, &__builtin_abort };", ""},
		{"struct { double (*f)(double); } s = { __builtin_sqrt };\nvoid f(void) { static double (*g)(double) = __builtin_fabs; }", ""},
		{"int f(char *p, char *q) { return (__builtin_strcmp)(p, q) + (*__builtin_strcmp)(p, q) + (&__builtin_strcmp)(p, q) + (**&__builtin_strcmp)(p, q); }", ""},
		{"int n = _Generic(__builtin_strlen, unsigned long (*)(const char *): 1) + _Generic(__builtin_fabs, double (*)(double): 1);", ""},
		{"void f(void) { int __builtin_memcpy = 1; }\nvoid g(int __builtin_strlen) { }", ""},
		// a built-in function that is no library function, where it is not converted to a pointer
		{"int n = sizeof(__builtin_expect) + sizeof __builtin_clz + _Alignof(__builtin_expect) + __alignof__(__builtin_trap);", ""},
		{"__typeof__(__builtin_expect) *p; __typeof__(__builtin_clz) myclz;", ""},
		{"int f(void) { return (__builtin_expect)(1, 1); }", ""},
		// nor where the value is not used: gcc 13 accepts all of these
		{"void f(void) { (void)__builtin_trap; __builtin_trap; (__builtin_trap); (void)(__builtin_expect); (void)(void)__builtin_unreachable; }", ""},
		{"int f(void) { for (__builtin_trap; ; __builtin_trap) break; return (__builtin_trap, 0); }", ""},
		{"void f(void) { (void)(0, __builtin_trap); (void)*__builtin_trap; ({ __builtin_trap; }); (void)({ __builtin_trap; }); }", ""},
		{"void f(void) { (void)__builtin_va_start; __builtin_prefetch; __builtin_trap, __builtin_trap; (void)__builtin_frame_address; }", ""},
		{"int f(void) { int __builtin_trap = 1; (void)__builtin_trap; return __builtin_trap + ({ __builtin_unreachable; 1; }); }", ""},
		// but it is used here: gcc's error too
		{"void f(void) { (void)&__builtin_trap; }", "test.c:1: built-in function '__builtin_trap' must be directly called"},
		{"void f(void) { (void)(long)__builtin_trap; }", "test.c:1: built-in function '__builtin_trap' must be directly called"},
		{"int f(void) { if (__builtin_trap) return 1; return 0; }", "test.c:1: built-in function '__builtin_trap' must be directly called"},
		{"int f(void) { return !__builtin_trap; }", "test.c:1: built-in function '__builtin_trap' must be directly called"},
		{"void f(void) { (void)(1 ? 0 : __builtin_trap); }", "test.c:1: built-in function '__builtin_trap' must be directly called"},
		{"void g(void (*)(void)); void f(void) { g(__builtin_trap); }", "test.c:1: built-in function '__builtin_trap' must be directly called"},
		{"void f(void) { void (*p)(void) = ({ __builtin_trap; }); }", "test.c:1: built-in function '__builtin_trap' must be directly called"},

		{"long (*p)(long, long) = __builtin_expect;", "test.c:1: built-in function '__builtin_expect' must be directly called"},
		{"int (*p)(unsigned) = __builtin_clz;", "test.c:1: built-in function '__builtin_clz' must be directly called"},
		{"void (*p)(void) = __builtin_trap;", "test.c:1: built-in function '__builtin_trap' must be directly called"},
		{"void *p = __builtin_va_start;", "test.c:1: built-in function '__builtin_va_start' must be directly called"},
		{"void *p = __builtin_unreachable;", "test.c:1: built-in function '__builtin_unreachable' must be directly called"},
		{"void *p = &__builtin_expect;", "test.c:1: built-in function '__builtin_expect' must be directly called"},
		{"__typeof__(&__builtin_expect) p;", "test.c:1: built-in function '__builtin_expect' must be directly called"},
		{"int f(void) { return __builtin_expect ? 1 : 2; }", "test.c:1: built-in function '__builtin_expect' must be directly called"},
		{"char *(*p)(char *, const char *) = __builtin_memcpy;", "test.c:1: initialization of incompatible pointer types"},
		{"int (*p)(double) = __builtin_abs;", "test.c:1: initialization of incompatible pointer types"},
		{"double abs(double); double (*p)(double) = __builtin_abs;", "test.c:1: initialization of incompatible pointer types"},
		{"int (*p)(int) = __builtin_exit;", "test.c:1: initialization of incompatible pointer types"},
		{"void f(void) { __builtin_memcpy = 0; }", "test.c:1: lvalue required as left operand of assignment"},
		{"void f(void) { __builtin_memcpy++; }", "test.c:1: lvalue required as increment operand"},
		// gcc: "'__builtin_foo' undeclared", and "must be directly called" for the two after it
		{"void *p = __builtin_foo;", "test.c:1: undefined variable '__builtin_foo'"},
		{"double (*p)(void) = __builtin_inf;", "test.c:1: undefined variable '__builtin_inf'"},
		{"void *p = __builtin_object_size;", "test.c:1: undefined variable '__builtin_object_size'"},
	} {
		err, warnings := compileWarnings(t, tt.src+"\n")
		if first, _, _ := strings.Cut(err, "\n"); first != tt.err || builtinConflicts(warnings) != strings.Count(tt.src, "double abs(double);") {
			t.Errorf("%s\n\tgot error %q, warnings %q\n\twant error %q", tt.src, err, warnings, tt.err)
		}
	}
}

// builtinConflicts returns the number of warnings in the compiler's output
// warnings if each is "conflicting types for built-in function", -1 if there
// is another.
func builtinConflicts(warnings string) int {
	n := strings.Count(warnings, ": warning: conflicting types for built-in function '")
	if n != strings.Count(warnings, "\n") {
		return -1
	}
	return n
}

// TestVLAMember: a member that is a variable length array (GNU) is refused
// with a message that says so, in a function and in a parameter list. gcc
// accepts each of these and, with -Wpedantic, says "a member of a structure or
// union cannot have a variably modified type": GASTON_CHECK_GCC asks it.
func TestVLAMember(t *testing.T) {
	refused := []string{
		"void f(int n) { struct { int a[n]; } s; (void)s; }",
		"void f(int n) { struct s { int a, b[n], c[n]; }; }",
		"void f(int n) { union { int a[n]; char c; } u; (void)u; }",
		"void f(int n) { struct { int a[n][3]; } s; (void)s; }",
		"void f(int n) { struct { int a[3][n]; } s; (void)s; }",
		"void f(int n) { struct { struct { int a[n]; } in; int z; } s; (void)s; }",
		"void f(int n) { struct { int a[n]; int w : 3; } s; (void)s; }",
		"void f(int n) { typedef int T[n]; struct { T a; } s; (void)s; }",
		"void f(int n) { typedef int T[n]; struct { int k; T a[2]; } s; (void)s; }",
		"void f(int a, struct { int b[a]; } *c) { }",
		"void f(int n) { int k = sizeof(struct { int a[n]; }); (void)k; }",
		"void f(int n) { struct { int a[n++]; } s; (void)s; }",
		"void f(void) { const int n = 4; struct { int a[n]; } s; (void)s; }",
		"void f(int n) { struct { int (*p)[n]; int a[n]; } s; (void)s; }",
		"void f(int n) { struct { int (*a[n])[2]; } s; (void)s; }",
		"void f(int n) { struct { int a[2][n]; } s; (void)s; }",
		// Known difference: in a parameter list the pointer is refused too.
		"void f(int n, struct { int (*p)[n]; } *s) { }",
	}
	for _, src := range refused {
		if err, _ := compileWarnings(t, src+"\n"); !strings.Contains(err, vlaMember) || strings.Contains(err, "constant expression") {
			t.Errorf("%s\n\tgot error %q", src, err)
		}
	}
	// What is no such member: a pointer to a variable length array type,
	// through a typedef name or written so (testdata/vla_pointer_member.c
	// runs these), a bound that is a constant expression; and what is another
	// error: the bound at file scope, which gcc refuses too, and a bound that
	// is no integer.
	for _, tt := range []struct{ src, want string }{
		{"void f(int n) { typedef int T[n]; struct { T *p; } s; (void)s; }", ""},
		{"void f(int n) { struct { int (*p)[n]; } s; (void)s; }", ""},
		{"void f(int n) { struct { char c; long (*q)[n][2]; int (*r[2])[n]; } s; (void)s; }", ""},
		{"void f(int n) { union { int (*p)[n]; void *v; } u; (void)u; }", ""},
		{"int f(int n) { return sizeof(struct { int (*p)[n]; }) + sizeof(*((struct { int k; int (*p)[n]; } *)0)->p); }", ""},
		{"void f(void) { struct { int a[(int)1.5 + 1]; } s; (void)s; }", ""},
		{"void f(void) { enum { N = 3 }; struct { int a[N]; char b[sizeof(int[N])]; } s; (void)s; }", ""},
		{"int n; struct s { int a[n]; };", "not an integer constant expression: " + notConstant},
		{"void f(double n) { struct { int a[n]; } s; }", "not an integer constant expression: it is a floating-point expression"},
	} {
		if err, _ := compileWarnings(t, tt.src+"\n"); tt.want == "" && err != "" || !strings.Contains(err, tt.want) || strings.Contains(err, vlaMember) {
			t.Errorf("%s\n\tgot error %q, want %q", tt.src, err, tt.want)
		}
	}
	if !checkGcc() {
		return
	}
	files := make(map[string]string)
	for i, src := range refused {
		files[fmt.Sprintf("r%d.c", i)] = src + "\n"
	}
	dir := tree(t, files)
	for i, src := range refused {
		r := runIn(t, dir, "gcc", "-fsyntax-only", "-Wpedantic", fmt.Sprintf("r%d.c", i))
		if r.status != 0 || !strings.Contains(r.stderr, "a member of a structure or union cannot have a variably modified type") {
			t.Errorf("gcc: %s\n\texit %d\n%s", src, r.status, r.stderr)
		}
	}
}

// builtinRow is a use of a built-in function: accepted where want is "", else
// refused with that error. gcc is what gcc 13 does with it: "" for accepted
// without a warning, the option of the warning where it only warns
// (-Wint-conversion, an error from gcc 14 on), else the text of its error.
type builtinRow struct{ src, want, gcc string }

// checkBuiltinRows compiles the rows, and with GASTON_CHECK_GCC asks gcc.
func checkBuiltinRows(t *testing.T, tests []builtinRow) {
	t.Helper()
	for _, tt := range tests {
		if err, _ := compileWarnings(t, tt.src+"\n"); tt.want == "" && err != "" || !strings.Contains(err, tt.want) {
			t.Errorf("%s\n\tgot error %q, want %q", tt.src, err, tt.want)
		}
	}
	if !checkGcc() {
		return
	}
	files := make(map[string]string)
	for i, tt := range tests {
		files[fmt.Sprintf("r%d.c", i)] = tt.src + "\n"
	}
	dir := tree(t, files)
	for i, tt := range tests {
		// Compiled, not only parsed: gcc finds some errors when it expands
		// the call.
		r := runIn(t, dir, "gcc", "-S", "-o", "/dev/null", fmt.Sprintf("r%d.c", i))
		switch {
		case tt.gcc == "":
			if r.status != 0 || strings.Contains(r.stderr, "warning") {
				t.Errorf("gcc: %s\n\texit %d\n%s", tt.src, r.status, r.stderr)
			}
		case strings.HasPrefix(tt.gcc, "-W"):
			if r.status != 0 || !strings.Contains(r.stderr, "["+tt.gcc+"]") {
				t.Errorf("gcc: %s\n\texit %d, want the warning %s\n%s", tt.src, r.status, tt.gcc, r.stderr)
			}
		default:
			if r.status == 0 || !strings.Contains(r.stderr, "error: ") || !strings.Contains(r.stderr, tt.gcc) {
				t.Errorf("gcc: %s\n\texit %d, want the error %q\n%s", tt.src, r.status, tt.gcc, r.stderr)
			}
		}
	}
}

// TestObjectSizeNull: the first argument of __builtin_object_size is a
// pointer or a null pointer constant, of which no object is known. Any other
// integer is gcc 13's warning and gcc 14's error, and the error here.
func TestObjectSizeNull(t *testing.T) {
	checkBuiltinRows(t, []builtinRow{
		{"long f(void) { return __builtin_object_size(0, 0) + __builtin_object_size((void *)0, 1) + __builtin_dynamic_object_size(0, 2); }", "", ""},
		{"long f(void) { return __builtin_object_size(5, 0); }", "'__builtin_object_size': the first argument is not a pointer", "-Wint-conversion"},
		{"long f(int x) { return __builtin_object_size(x, 0); }", "'__builtin_object_size': the first argument is not a pointer", "-Wint-conversion"},
		{"long f(double d) { return __builtin_object_size(d, 0); }", "'__builtin_object_size': the first argument is not a pointer", "incompatible type for argument 1"},
		{"struct S { int a; } s; long f(void) { return __builtin_object_size(s, 0); }", "'__builtin_object_size': the first argument is not a pointer", "incompatible type for argument 1"},
	})
}

// TestStackBuiltins: __builtin_stack_save and __builtin_stack_restore, and
// __builtin_extract_return_addr and __builtin_frob_return_addr, which are
// functions of the types that gcc gives them.
func TestStackBuiltins(t *testing.T) {
	checkBuiltinRows(t, []builtinRow{
		{"void *f(void *c) { return __builtin_extract_return_addr(c); }", "", ""},
		{"void *f(void *c) { return __builtin_frob_return_addr(c); }", "", ""},
		{"void *f(void) { return __builtin_extract_return_addr(__builtin_return_address(0)); }", "", ""},
		{"void f(void) { int *p = __builtin_stack_save(); __builtin_stack_restore(p); }", "", ""},
		{"void g(void *, int); int f(int i) { char *p = __builtin_stack_save(); void *q = __builtin_alloca(i); g(q, i); __builtin_stack_restore(p); return 6; }", "", ""},
		{"void *f(int c) { return __builtin_extract_return_addr(c); }", "arg 1: passing of non-pointer to pointer type", "-Wint-conversion"},
		{"void *f(void) { return __builtin_extract_return_addr(); }", "expects 1 args, got 0", "too few arguments to function"},
		{"void *f(char *c) { return __builtin_frob_return_addr(c, 1); }", "expects 1 args, got 2", "too many arguments to function"},
		{"void f(void) { __builtin_stack_save(1); }", "expects 0 args, got 1", "too many arguments to function"},
		{"void f(void) { __builtin_stack_restore(); }", "expects 1 args, got 0", "too few arguments to function"},
		{"void f(void) { __builtin_stack_restore(5); }", "arg 1: passing of non-pointer to pointer type", "-Wint-conversion"},
		{"void f(void) { long x = __builtin_stack_save(); }", "initialization of pointer to non-pointer type", "-Wint-conversion"},
	})
}

// TestArgumentBuiltinsRefused: the built-in functions that pass on the
// arguments of the function a call is in, which gcc has, are refused by name,
// and __has_builtin says so.
func TestArgumentBuiltinsRefused(t *testing.T) {
	checkBuiltinRows(t, []builtinRow{
		{"void *f(int a, double b) { return __builtin_apply_args(); }", "unsupported builtin '__builtin_apply_args'", ""},
		{"void g(int, ...); void f(void *x) { __builtin_apply((void (*)())g, x, 64); }", "unsupported builtin '__builtin_apply'", ""},
		{"void f(void *r) { __builtin_return(r); }", "unsupported builtin '__builtin_return'", ""},
		{"int g(int, ...); extern inline __attribute__((always_inline, gnu_inline)) int f(int a, ...) { return g(a, __builtin_va_arg_pack()); }", "unsupported builtin '__builtin_va_arg_pack'", ""},
		{"extern inline __attribute__((always_inline, gnu_inline)) int f(int a, ...) { return __builtin_va_arg_pack_len(); }", "unsupported builtin '__builtin_va_arg_pack_len'", ""},
	})
	for _, name := range []string{"apply", "apply_args", "return", "va_arg_pack", "va_arg_pack_len"} {
		if hasBuiltin(builtinPrefix + name) {
			t.Errorf("__has_builtin(__builtin_%s) is 1", name)
		}
	}
}

// TestClearPadding: the argument of __builtin_clear_padding is a pointer to
// an object of complete type that is neither const nor atomic and has no
// flexible array member in it; the errors are gcc's. (What the call does is
// in testdata/clear_padding.c.)
func TestClearPadding(t *testing.T) {
	const s = "struct S { char a; long long b; }; "
	const arg = "argument 1 in call to function '__builtin_clear_padding' "
	checkBuiltinRows(t, []builtinRow{
		{s + "void f(struct S *p) { __builtin_clear_padding(p); }", "", ""},
		{s + "void f(volatile struct S *p, struct S *restrict r, struct S *const c) { __builtin_clear_padding(p); __builtin_clear_padding(r); __builtin_clear_padding(c); }", "", ""},
		{s + "struct S g; void f(struct S a[4], int n) { struct S v[n]; __builtin_clear_padding(a); __builtin_clear_padding(&g); __builtin_clear_padding(&v); __builtin_clear_padding(v); }", "", ""},
		{s + "void f(struct S *p) { (void)__builtin_clear_padding(p); }", "", ""},
		{s + "int f(struct S *p) { return (__builtin_clear_padding(p), 1); }", "", ""},
		{"void f(const int (*p)[3]) { __builtin_clear_padding(p); }", "", ""}, // the elements are const, the array is not
		{"struct C { const char a; long b; }; void f(struct C *p) { __builtin_clear_padding(p); }", "", ""},
		{"void f(double *p, _Bool *b, long double *l, _Complex double *c, __int128 *i) { __builtin_clear_padding(p); __builtin_clear_padding(b); __builtin_clear_padding(l); __builtin_clear_padding(c); __builtin_clear_padding(i); }", "", ""},
		{"void f(void (*p)(void)) { __builtin_clear_padding(p); __builtin_clear_padding(f); __builtin_clear_padding(&f); }", "", ""},
		{"struct T { struct { char a; long b; } c[0]; char d; }; void f(int n) { struct T a[n][0], b[7][0], c; __builtin_clear_padding(a); __builtin_clear_padding(&a); __builtin_clear_padding(&b); __builtin_clear_padding(&c); }", "", ""},
		{s + "void f(const struct S *p) { __builtin_clear_padding(p); }", arg + "has pointer to 'const' type", "has pointer to 'const' type ('const struct S *')"},
		{s + "const struct S g; void f(void) { __builtin_clear_padding(&g); }", arg + "has pointer to 'const' type", "has pointer to 'const' type"},
		{s + "void f(_Atomic struct S *p) { __builtin_clear_padding(p); }", arg + "has pointer to '_Atomic' type", "has pointer to '_Atomic' type"},
		{s + "void f(struct S v) { __builtin_clear_padding(v); }", arg + "does not have pointer type", "does not have pointer type"},
		{"void f(void) { __builtin_clear_padding(0); }", arg + "does not have pointer type", "does not have pointer type"},
		{"void f(long x) { __builtin_clear_padding(x); }", arg + "does not have pointer type", "does not have pointer type"},
		{"void f(void *p) { __builtin_clear_padding(p); }", arg + "points to incomplete type", "points to incomplete type"},
		{"struct I; void f(struct I *p) { __builtin_clear_padding(p); }", arg + "points to incomplete type", "points to incomplete type"},
		{"enum E; void f(enum E *p) { __builtin_clear_padding(p); }", arg + "points to incomplete type", "points to incomplete type"},
		{"void f(int (*p)[]) { __builtin_clear_padding(p); }", arg + "points to incomplete type", "points to incomplete type"},
		{"struct F { char a; int n; long b[]; }; void f(struct F *p) { __builtin_clear_padding(p); }",
			"flexible array member 'b' does not have well defined padding bits for '__builtin_clear_padding'",
			"flexible array member 'b' does not have well defined padding bits for '__builtin_clear_padding'"},
		{"union U { char a; struct { int n; long b[]; } s; }; void f(union U *p) { __builtin_clear_padding(p); }",
			"flexible array member 'b' does not have well defined padding bits", "flexible array member 'b' does not have well defined padding bits"},
		{"void f(void) { __builtin_clear_padding(); }", "expects 1 args, got 0", "too few arguments to function"},
		{"void f(int *p) { __builtin_clear_padding(p, 1); }", "expects 1 args, got 2", "too many arguments to function"},
		{"void f(int *p) { int x = __builtin_clear_padding(p); }", "void cannot be converted to a scalar", "void value not ignored as it ought to be"},
		{"void f(void) { void (*q)(void *) = __builtin_clear_padding; }", "built-in function '__builtin_clear_padding' must be directly called", "must be directly called"},
	})
}

// TestFfsSignature: __builtin_ffs, __builtin_ffsl and __builtin_ffsll take an
// argument of a signed type, as gcc declares them and as ffs, ffsl and ffsll
// do. The other bit builtins take an unsigned one.
func TestFfsSignature(t *testing.T) {
	st := newSymTable()
	for name, want := range map[string]TypeKind{
		"__builtin_ffs": TypeInt, "__builtin_ffsl": TypeLong, "__builtin_ffsll": TypeLong,
		"__builtin_clz": TypeUnsignedInt, "__builtin_ctzl": TypeUnsignedLong, "__builtin_popcountll": TypeUnsignedLong,
	} {
		if sig := st.funcs[name]; sig == nil || len(sig.Params) != 1 || sig.Params[0] != want {
			t.Errorf("%s: got %+v, want one parameter of type %v", name, sig, want)
		}
	}
}
