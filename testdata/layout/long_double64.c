/* Run twice: with long double of 16 bytes and with -mlong-double-64. */
#include <stdarg.h>
int printf(const char *, ...);
struct s { char c; long double d; char e; };
struct h { long double a, b; };
long double g = 1.25L, ga[3] = {1, 2, 3};
long double add(long double a, int i, long double b, double c) { return a + i * b + c; }
struct h swap(struct h x) { struct h r; r.a = x.b; r.b = x.a; return r; }
double sum(int n, ...)
{
	va_list ap; double r = 0;
	va_start(ap, n);
	while (n--) { r = r * 10 + va_arg(ap, long double); r = r * 10 + va_arg(ap, int); }
	va_end(ap);
	return r;
}

int main(void)
{
	long double l = 2.5L, *p = ga, arr[4];
	struct h x = {3, 4};
	printf("%d %d %d %d %d\n", (int)sizeof l, (int)_Alignof(long double), (int)sizeof(struct s), (int)sizeof ga, (int)sizeof(struct h));
	printf("%d %d %d\n", (int)((char *)(p + 1) - (char *)p), (int)((char *)&arr[3] - (char *)arr), (int)(&arr[3] - arr));
	printf("%d %d %d\n", __SIZEOF_LONG_DOUBLE__, __LDBL_MANT_DIG__, __LDBL_MAX_EXP__);
	l += g; *++p = l; arr[0] = p[1] * p[0];
	printf("%g %g %g %g\n", (double)l, (double)ga[1], (double)ga[2], (double)arr[0]);
	x = swap(x);
	printf("%g %g %g %g\n", (double)x.a, (double)x.b, (double)add(1.5L, 2, 3, 4.25), sum(2, 1.0L, 2, 3.0L, 4));
	return 0;
}
