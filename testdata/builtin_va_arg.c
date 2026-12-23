/* __builtin_va_arg as an expression, with the type names it is used with. */
#include <stdarg.h>
#include <stdio.h>

struct pair { long x, y; };
typedef unsigned long ulong_t;
typedef struct pair *pairp;

static long sum(int n, ...)
{
	va_list ap;
	long r;
	va_start(ap, n);
	r = __builtin_va_arg(ap, int);
	r += __builtin_va_arg(ap, long) * 10;
	r += __builtin_va_arg(ap, ulong_t) * 100;
	r += *__builtin_va_arg(ap, char *);
	r += __builtin_va_arg(ap, struct pair *)->y * 1000;
	r += __builtin_va_arg(ap, pairp)->x * 10000;
	r += (long)__builtin_va_arg(ap, double) * 100000;
	va_end(ap);
	return r;
}

int main(void)
{
	struct pair p = { 5, 6 };
	printf("%ld\n", sum(7, 1, 2L, 3UL, "A", &p, &p, 7.5));
	return 0;
}
