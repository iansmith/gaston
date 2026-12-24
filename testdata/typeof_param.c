/* typeof(expression) in the type of a parameter and in the type a function
   returns: both are part of the function's type. */
int printf(const char *, ...);
struct s { int a; long b; } sv = { 3, 4 };
int iv = 7; double dv = 2.5; long arr[4] = { 1, 2, 3, 4 }; const short cs = 9;
int twice(int x) { return 2 * x; }

static long g1(__typeof__(iv) p) { return p + sizeof p; }
static long g2(__typeof__(dv) p, __typeof__(arr) q, __typeof__(&sv) r) { return sizeof p * 100 + sizeof q * 10 + sizeof *r + q[2] + r->a; }
static __typeof__(dv) g3(int a, __typeof__(a + 1L) b) { return sizeof b + a + 0.25; }
static long g4(int n, __typeof__(n) m, __typeof__(sv.a) k) { return n + m + k + sizeof m; }
long g5(__typeof__(iv) p);
long g5(int p) { return p * 2; }
static int g6(__typeof__(twice) fn, __typeof__(fn) fn2, __typeof__(twice) *fn3) { return fn(1) + fn2(10) + fn3(100); }
static __typeof__(sv) g7(__typeof__(sv) v) { v.a += 10; v.b *= 2; return v; }
static __typeof__(twice) *g8(void) { return twice; }
static const __typeof__(iv) *g9(void) { return &iv; }
static __typeof__(iv) (*g10(int a))(__typeof__(iv)) { return a ? twice : 0; }
typedef __typeof__(dv) D;
static D g11(D a, D b) { return a / b; }
typedef __typeof__(cs) F(__typeof__(cs) a, __typeof__(arr[0]) b);
static F g12;
static const short g12(const short a, long b) { return a + b; }
static long g13(p, q) __typeof__(iv) p; __typeof__(dv) q; { return sizeof p * 10 + sizeof q + p; }
struct cb { __typeof__(iv) (*call)(__typeof__(iv)); __typeof__(dv) (*ratio)(__typeof__(dv), __typeof__(dv)); };
static int g14(__typeof__(iv++) p) { return p + iv; }
static long g15(__typeof__((char)1) c, __typeof__(1.5f) f, __typeof__(1 ? 1 : 1u) u) { return sizeof c + 10 * sizeof f + (u - 2 > 0); }

int main(void) {
	int loc = 1;
	long local(__typeof__(loc) p, __typeof__(&loc) q);
	struct cb cb = { twice, g11 };
	struct s r = g7(sv);
	printf("%ld %ld %g %ld %ld\n", g1(1), g2(1, arr, &sv), g3(1, 2), g4(1, 2, 3), g5(21));
	printf("%d %d %ld %d %d %d\n", g6(twice, twice, twice), r.a, r.b, g8()(4), *g9(), g10(1)(5));
	printf("%g %d %ld %d %g %d %ld\n", g11(1, 4), g12(3, 4), g13(5, 1.5), cb.call(6), cb.ratio(3, 2), g14(1), g15('a', 1, 1));
	printf("%d %d %d %d %d\n", (int)sizeof g3(1, 2), (int)sizeof g7(sv), (int)sizeof g12(1, 2), (int)sizeof local(1, &loc), (int)sizeof g10(0));
	printf("%d %d %d\n", __builtin_types_compatible_p(__typeof__(g5), long(int)), __builtin_types_compatible_p(__typeof__(g2), long(double, long *, struct s *)),
		__builtin_types_compatible_p(__typeof__(g9), const int *(void)));
	printf("%g\n", ((__typeof__(dv)(*)(__typeof__(dv), __typeof__(dv)))cb.ratio)(9, 2));
	return 0;
}
