/* abs, labs, llabs, imaxabs, fabs, fabsf and fabsl are operations, by their
   own names and as __builtin_: the values, the argument evaluated once and
   converted to the parameter's type, and constants. */
#include <stdio.h>
#include <limits.h>
#include <math.h>
#include <stdlib.h>
#include <inttypes.h>
#include <string.h>

int g_int = abs(-5);
long g_long = labs(-7L);
long long g_ll = __builtin_llabs(-9LL);
double g_double = fabs(-2.5);
float g_float = __builtin_fabsf(-1.5f);
double g_inf = __builtin_fabs(-__builtin_inf());
int g_min = abs(-INT_MAX - 1);
enum { E = abs(-3) };

static int calls;
static int next(int v) { calls++; return v; }
static double nextd(double v) { calls++; return v; }

static unsigned long long bits(double d) { unsigned long long u; memcpy(&u, &d, 8); return u; }
static unsigned bitsf(float f) { unsigned u; memcpy(&u, &f, 4); return u; }

int main(void)
{
	static long s = labs(-11);
	int ints[] = {0, 1, -1, 42, -42, INT_MAX, -INT_MAX, INT_MIN};
	long longs[] = {0, -1, 123456789012L, -123456789012L, LONG_MAX, -LONG_MAX, LONG_MIN, INT_MIN};
	double doubles[] = {0.0, -0.0, 1.5, -1.5, 1e300, -1e300, 5e-324, -5e-324, INFINITY, -INFINITY, NAN, -NAN};
	volatile int vi = -6;
	volatile double vd = -6.25;
	short sh = -300;
	signed char sc = -100;
	unsigned u = 4000000000u;
	_Bool b = 1;
	int (*pabs)(int) = abs;
	double (*pfabs)(double) = fabs;

	printf("constants: %d %ld %lld %g %g %g %d %d %ld\n", g_int, g_long, g_ll, g_double, (double)g_float, g_inf, g_min, E, s);
	for (int i = 0; i < 8; i++)
		printf("abs(%d) = %d %d\n", ints[i], abs(ints[i]), __builtin_abs(ints[i]));
	for (int i = 0; i < 8; i++)
		printf("labs(%ld) = %ld %ld, llabs %lld %lld, imaxabs %ld %ld\n", longs[i], labs(longs[i]), __builtin_labs(longs[i]),
			llabs(longs[i]), __builtin_llabs(longs[i]), (long)imaxabs(longs[i]), (long)__builtin_imaxabs(longs[i]));
	for (int i = 0; i < 12; i++) {
		long double ld = doubles[i];
		printf("fabs(%g) = %016llx %016llx, fabsf %08x %08x, fabsl %g %g\n", doubles[i], bits(fabs(doubles[i])),
			bits(__builtin_fabs(doubles[i])), bitsf(fabsf((float)doubles[i])), bitsf(__builtin_fabsf((float)doubles[i])),
			(double)fabsl(ld), (double)__builtin_fabsl(ld));
	}
	/* The argument is converted as for a call, and evaluated once. */
	printf("converted: %d %d %d %d %d %ld %g %g %g\n", abs(sh), abs(sc), abs(b), abs(-7.9), abs(u), labs(sh), fabs(-3), fabs(sh), (double)fabsf(-2));
	printf("once: %d %g %d", abs(next(-4)), fabs(nextd(-4.5)), abs(vi--));
	printf(" %g, %d calls, %d\n", fabs(vd), calls, vi);
	printf("types: %d %d %d %d %d %d %d\n", (int)sizeof abs(1), (int)sizeof labs(1), (int)sizeof llabs(1),
		(int)sizeof fabs(1), (int)sizeof fabsf(1), (int)sizeof(fabsl(1)) == (int)sizeof(long double), (int)sizeof imaxabs(1));
	/* In larger expressions, as an argument and nested. */
	printf("nested: %d %g %ld\n", abs(abs(-3) - abs(-10)), fabs(fabs(-1.5) - 4.0) * 2, labs(labs(-5) - 100) + abs(-1));
	/* Through a pointer the library's function is called. */
	printf("pointers: %d %g\n", pabs(-8), pfabs(-8.5));
	switch (3) {
	case abs(-3):
		printf("case label\n");
	}
	return 0;
}
