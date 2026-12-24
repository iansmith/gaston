/* The caller of the mixed program, for gcc -O2: ten integers and eight
 * doubles are live across the call of call_set, in the registers that a
 * function preserves. */
#include <stdio.h>

int call_set(int);

__attribute__((noinline)) static double check(long a, long b, long c, long d, long e, long f, long g, long h, long i, long j,
	double p, double q, double r, double s, double t, double u, double v, double w)
{
	int got = call_set(5);
	return got + a + 2 * b + 3 * c + 4 * d + 5 * e + 6 * f + 7 * g + 8 * h + 9 * i + 10 * j +
		p + 2 * q + 3 * r + 4 * s + 5 * t + 6 * u + 7 * v + 8 * w;
}

int main(void)
{
	volatile long one = 1;
	volatile double half = 0.5;
	printf("%.1f\n", check(one, one + 1, one + 2, one + 3, one + 4, one + 5, one + 6, one + 7, one + 8, one + 9,
		half, half + 1, half + 2, half + 3, half + 4, half + 5, half + 6, half + 7));
	return 0;
}
