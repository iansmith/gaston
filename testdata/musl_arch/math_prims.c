/* The routines that stand for src/math/aarch64, called directly and through
 * pointers. Every check has a result that a neighbouring routine gets wrong. */
#include "util.h"

#define DECLARE(T, f) \
	T ceil##f(T), floor##f(T), trunc##f(T), round##f(T), rint##f(T), nearbyint##f(T); \
	T fabs##f(T), sqrt##f(T), fmax##f(T, T), fmin##f(T, T), fma##f(T, T, T); \
	long lrint##f(T), lround##f(T); \
	long long llrint##f(T), llround##f(T);
DECLARE(double, )
DECLARE(float, f)

#define CHECK(T, f, eps) do { \
	static T (*const round_to[])(T) = \
		{ceil##f, floor##f, trunc##f, round##f, rint##f, nearbyint##f}; \
	static const signed char want[][6] = { \
		{3, 2, 2, 3, 2, 2}, {-2, -3, -2, -3, -2, -2}, \
	}; \
	volatile T half = 2.5, nan = 0; \
	nan = nan / nan; \
	for (int i = 0; i < 6; i++) { \
		check("round " #T, round_to[i](half) == want[0][i], 1); \
		check("round -" #T, round_to[i](-half) == want[1][i], 1); \
	} \
	check("lrint" #f, lrint##f(half), 2); \
	check("lrint" #f " -", lrint##f(-half - 1), -4); \
	check("llrint" #f, llrint##f(half * 0x1p40), 0x28000000000); \
	check("lround" #f, lround##f(half), 3); \
	check("lround" #f " -", lround##f(-half), -3); \
	check("llround" #f, llround##f(-half * 0x1p40), -0x28000000000); \
	check("fabs" #f, fabs##f(-half) == half, 1); \
	check("sqrt" #f, sqrt##f(half * half) == half, 1); \
	check("fmax" #f, fmax##f(-half, half) == half, 1); \
	check("fmax" #f " nan", fmax##f(nan, half) == half, 1); \
	check("fmin" #f, fmin##f(half, -half) == -half, 1); \
	check("fmin" #f " nan", fmin##f(half, nan) == half, 1); \
	check("fma" #f, fma##f(half, 2, 7) == 12, 1); \
	/* (1+e)(1-e) - 1 is -e*e only when the product is not rounded. */ \
	check("fma" #f " exact", fma##f(1 + (T)eps, 1 - (T)eps, -1) == -(T)eps * (T)eps, 1); \
} while (0)

void _start_c(long *p)
{
	CHECK(double, , 0x1p-40);
	CHECK(float, f, 0x1p-20);
	finish();
}
