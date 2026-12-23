#include <stdarg.h>
#include "va.h"
void putl(long v);
void putd(double d);

void show1(int c, va_list *ap)
{
	if (c == 'c') putl(va_arg(*ap, int));
	if (c == 'u') putl(va_arg(*ap, unsigned int));
	if (c == 'l') putl(va_arg(*ap, long));
	if (c == 's') { char *s = va_arg(*ap, char *); putl(s[0] * 1000 + s[1]); }
	if (c == 'd') putd(va_arg(*ap, double));
	if (c == 'w') { wide w; w = va_arg(*ap, wide); putd(VALUE(w)); }
	if (c == 'q') { i128 q; q = va_arg(*ap, i128); putl((long)q); putl((long)(q >> 64)); }
	if (c == '3') { struct c3 s; s = va_arg(*ap, struct c3); putl(s.a * 10000 + s.b * 100 + s.c); }
	if (c == '2') { struct l2 s = va_arg(*ap, struct l2); putl(s.a); putl(s.b); }
	if (c == 'B') { struct l3 s = va_arg(*ap, struct l3); putl(s.a + s.b * 10 + s.c * 100); }
	if (c == 'C') putl(va_arg(*ap, struct c17).a[16]);
	if (c == 'f') { struct f3 s = va_arg(*ap, struct f3); putd(s.a); putd(s.b); putd(s.c); }
	if (c == 'D') { struct d2 s = va_arg(*ap, struct d2); putd(s.a); putd(s.b); }
	if (c == 'E') putd(va_arg(*ap, struct d5).e);
}

void showlist(const char *fmt, valist ap)
{
	va_list own;
	va_copy(own, ap);
	while (*fmt) { show1(*fmt, &own); fmt = fmt + 1; }
	va_end(own);
}

void show(const char *fmt, ...)
{
	va_list ap;
	va_start(ap, fmt);
	showlist(fmt, ap);
	va_end(ap);
}

void shownamed(int a, double b, struct l2 c, float d, struct f3 e, const char *fmt, ...)
{
	va_list ap;
	putd(a + b + c.a + c.b + d + e.a + e.b + e.c);
	va_start(ap, fmt);
	showlist(fmt, ap);
	va_end(ap);
}

void showfull(int a, int b, int c, int d, int e, int f, int g, int h, int i,
              double j, double k, double l, double m, double n, double o, double p, double q, double r,
              const char *fmt, ...)
{
	va_list ap;
	putd(a + b + c + d + e + f + g + h + i * 10 + j + k + l + m + n + o + p + q + r * 10);
	va_start(ap, fmt);
	showlist(fmt, ap);
	va_end(ap);
}

/* va_start again, and a copy taken half way. */
long twice(int n, ...)
{
	va_list ap, half;
	long r;
	int i;
	r = 0;
	va_start(ap, n);
	for (i = 0; i < n; i++) {
		if (i == n / 2) va_copy(half, ap);
		r = r + va_arg(ap, int);
	}
	va_end(ap);
	for (i = n / 2; i < n; i++) r = r + 1000 * va_arg(half, int);
	va_end(half);
	va_start(ap, n);
	r = r + 1000000 * va_arg(ap, int);
	va_end(ap);
	return r;
}

/* The names musl's <stdarg.h> uses. */
long steps(int n, ...)
{
	__builtin_va_list ap[2];
	long r;
	__builtin_va_start(ap[1], n);
	__builtin_va_copy(ap[0], ap[1]);
	r = 0;
	while (n > 0) { r = r * 2 + __builtin_va_arg(ap[0], long); n = n - 1; }
	__builtin_va_end(ap[0]);
	__builtin_va_end(ap[1]);
	return r;
}

struct l3 vastruct(int n, ...)
{
	va_list ap;
	struct l3 r;
	va_start(ap, n);
	r.a = va_arg(ap, long); r.b = va_arg(ap, double); r.c = va_arg(ap, int);
	va_end(ap);
	return r;
}

double vadbl(double first, ...)
{
	va_list ap;
	double d;
	va_start(ap, first);
	d = first;
	while (d != 0) { first = first + d; d = va_arg(ap, double); }
	va_end(ap);
	return first;
}

void viaptr(void (*fn)(const char *, ...))
{
	fn("cdsdcdcdcdcdcdcdcds", 1, 1.5, "ab", 2.5, 3, 3.5, 4, 4.5, 5, 5.5, 6, 6.5, 7, 7.5, 8, 8.5, 9, 9.5, "yz");
}
