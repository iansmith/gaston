/* gcc's functions that round and convert in one step, and its power with an
   integer exponent, at run time and in constant expressions. */
int printf(const char *, ...);

#define EACH(X, x) \
	X(ifloor, x) X(iceil, x) X(lfloor, x) X(lceil, x) X(llfloor, x) X(llceil, x) X(iround, x) X(irint, x)
#define THREE(name, x) printf(" %lld %lld %lld", (long long)__builtin_##name(x), \
	(long long)__builtin_##name##f(x), (long long)__builtin_##name##l(x));
#define TYPE(e) _Generic(&(__typeof__(e)){0}, int *: "int", long *: "long", long long *: "long long", \
	float *: "float", double *: "double", long double *: "long double")
#define TYPES(name, x) printf(" %s %s %s", TYPE(__builtin_##name(x)), TYPE(__builtin_##name##f(x)), TYPE(__builtin_##name##l(x)));

/* Constants. */
int c1 = __builtin_ifloor(-2.5), c2 = __builtin_iceilf(2.5f), c3 = __builtin_iroundl(-2.5L), c4 = __builtin_ifloor(-2147483648.0);
long c5 = __builtin_lfloor(-0x1p63), c6 = __builtin_lceil(1e18), c7 = __builtin_lround(2.5);
long long c8 = __builtin_llfloorl(-0.5L), c9 = __builtin_llceilf(-0.5f), c10 = __builtin_llroundf(-3.5f);
double p1 = __builtin_powi(1.1, 10), p2 = __builtin_powi(1.1, -10), p3 = __builtin_powi(0.0, -1), p4 = __builtin_powi(-0.0, -3);
double p5 = __builtin_powi(1.0000001, 2147483647), p6 = __builtin_powi(0.3, 620), p7 = __builtin_powi(2, -1074), p8 = __builtin_powi(3, (-0x7fffffff - 1));
float p9 = __builtin_powif(1.1f, 7), p10 = __builtin_powif(0.7f, 280), p11 = __builtin_powif(10, 39);
int w1 = __builtin_iceil(-2147483649.0), w2 = __builtin_iround(2147483647.5), w3 = __builtin_ifloor(4294967295.5);
long w4 = __builtin_lfloor(0x1p63);
int array[__builtin_ifloor(3.5)];
enum { E = __builtin_iceil(1.5) };
_Static_assert(__builtin_powi(2.0, 10) == 1024 && __builtin_constant_p(__builtin_ifloor(2.0)), "");

/* The names without the prefix are the program's. */
static int powi(int a) { return a + 1; }
static int ifloor(char *s) { return *s; }

/* %a writes a subnormal number in more than one way. */
static unsigned long bits(double x) { union { double d; unsigned long l; } u = { x }; return u.l; }

static int calls;
static double next(void) { calls++; return 2.5; }

int main(void)
{
	static const double values[] = { 0, -0.0, 0.5, -0.5, 1.5, 2.5, -2.5, 0.49999997, 1e6 + 0.5, -1e6 - 0.25, 16777215.5, 2147483647, -2147483648.0 };
	for (unsigned i = 0; i < sizeof values / sizeof *values - 2; i++) {
		volatile double x = values[i];
		printf("%g:", x);
		EACH(THREE, x)
		printf("\n");
	}
	volatile double big = 1e30, small = -1e30, nan = __builtin_nan(""), top = 2147483647.5, high = 1e15 + 0.5;
	printf("%d %d %d %d\n", __builtin_ifloor(big), __builtin_iceil(small), __builtin_ifloor(nan), __builtin_ifloor(top));
	printf("%ld %ld %ld %lld\n", __builtin_lfloor(big), __builtin_lceil(small), __builtin_lceil(nan), __builtin_llfloor(-high));
	EACH(TYPES, 1)
	printf(" %s %s %s\n", TYPE(__builtin_powi(1, 1)), TYPE(__builtin_powif(1, 1)), TYPE(__builtin_powil(1, 1)));

	printf("%d %d %d %d %ld %ld %ld %lld %lld %lld\n", c1, c2, c3, c4, c5, c6, c7, c8, c9, c10);
	printf("%lx %lx %lx %lx %lx %lx %lx %lx %lx %lx %lx\n", bits(p1), bits(p2), bits(p3), bits(p4), bits(p5), bits(p6), bits(p7), bits(p8), bits(p9), bits(p10), bits(p11));
	printf("%d %d\n", (int)sizeof array, E);
	printf("%d %d %d %ld\n", w1, w2, w3, w4);

	static const int powers[] = { 0, 1, 2, 3, 7, 10, 31, 100, 1023, 2147483647 };
	static const double bases[] = { 1.1, -0.9, 3, 0, -0.0, 1.0000001, 0x1.fffffep127 };
	for (unsigned i = 0; i < sizeof bases / sizeof *bases; i++) {
		volatile double x = bases[i];
		for (unsigned j = 0; j < sizeof powers / sizeof *powers; j++) {
			volatile int n = powers[j];
			printf(" %lx %lx %lx %lx", bits(__builtin_powi(x, n)), bits(__builtin_powi(x, -n)), bits(__builtin_powif(x, n)), bits(__builtin_powif(x, -n)));
		}
		printf("\n");
	}
	volatile int least = -0x7fffffff - 1;
	volatile double one = 1.0000001;
	printf("%lx %lx %lx\n", bits(__builtin_powi(one, least)), bits(__builtin_powi(1.1, 10)), bits(__builtin_powif(1.1f, -7)));
	printf("%g %g\n", (double)__builtin_powil(2, 100), (double)__builtin_powil(big, -1));

	int r = __builtin_ifloor(next()) + __builtin_iround(next()) + (int)__builtin_powi(next(), 2);
	__builtin_iceil(next());
	(void)__builtin_powi(next(), calls);
	printf("%d %d %d %d\n", r, calls, powi(1), ifloor("a"));
	int k = 7;
	__builtin_ifloor(k++);
	printf("%d %d\n", k, __builtin_iceil(k) + __builtin_ifloor('a') + (int)__builtin_powi(k, 2.9));
	switch (3) { case __builtin_iceil(2.5): printf("case\n"); }
	return 0;
}
