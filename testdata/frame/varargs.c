/* va_arg in loops: each argument is fetched through the va_list while the
   expressions around it use temporaries, also struct and 128-bit ones. */
#include <stdio.h>
#include <stdarg.h>

struct pt { long x, y; };
struct big { long v[5]; };
struct fl { double a, b; };

static struct big bg(long x) { struct big b = { { x, x + 1, x * 2, -x, x * x } }; return b; }
static long sumb(struct big b) { return b.v[0] + b.v[1] * 3 + b.v[2] * 5 + b.v[3] * 7 + b.v[4]; }

static long ints(int n, ...)
{
	va_list ap;
	long r = 0;
	va_start(ap, n);
	for (int i = 0; i < n; i++)
		r = r * 31 + (va_arg(ap, int) + i) * (va_arg(ap, long) - r) + (i & 1 ? va_arg(ap, int) : -va_arg(ap, int));
	va_end(ap);
	return r;
}

static double mixed(const char *fmt, ...)
{
	va_list ap, again;
	double r = 0;
	va_start(ap, fmt);
	va_copy(again, ap);
	for (int pass = 0; pass < 2; pass++) {
		va_list *cur = pass ? &again : &ap;
		for (const char *p = fmt; *p; p++) {
			switch (*p) {
			case 'i': r += va_arg(*cur, int) * (r > 100 ? 0.5 : 2.0); break;
			case 'l': r -= (double)(va_arg(*cur, long) % 1000) + sumb(bg((long)r & 7)); break;
			case 'd': r = r * 0.75 + va_arg(*cur, double) * (p - fmt + 1); break;
			case 'p': { struct pt q = va_arg(*cur, struct pt); r += q.x * 3 - q.y; } break;
			case 'b': r += sumb(va_arg(*cur, struct big)) % 977 + sumb(bg(p - fmt)); break;
			case 'f': r += va_arg(*cur, struct fl).b - (double)((long)r % 13); break;
			case 'w': r += (double)(long)(va_arg(*cur, __int128) >> 60) * 0.001; break;
			case 's': r += va_arg(*cur, const char *)[1]; break;
			}
		}
	}
	va_end(again);
	va_end(ap);
	return r;
}

static long forward(int n, va_list ap)
{
	long r = 0;
	while (n-- > 0)
		r += (va_arg(ap, long) ^ r) * (n + 1) + sumb(bg(n)) - sumb(va_arg(ap, struct big));
	return r;
}

static long outer(int n, ...)
{
	va_list ap;
	long r;
	va_start(ap, n);
	r = forward(n / 2, ap) * 3 + forward(n - n / 2, ap);
	va_end(ap);
	return r;
}

int main(void)
{
	printf("%ld\n", ints(0));
	printf("%ld\n", ints(6, 1, 2L, 3, 4, 5L, 6, 7, 8L, 9, 10, 11L, 12, 13, 14L, 15, 16, 17L, 18));
	printf("%.6f\n", mixed(""));
	printf("%.6f\n", mixed("ildpbfwsildddddddddiiiiiiiiipbfw",
	       1, 2L, 3.5, (struct pt){ 4, 5 }, bg(6), (struct fl){ 7.5, 8.25 }, (__int128)9 << 70, "xyz",
	       10, 11L, 1.0, 2.0, 3.0, 4.0, 5.0, 6.0, 7.0, 8.0, 9.0, 12, 13, 14, 15, 16, 17, 18, 19, 20,
	       (struct pt){ -1, -2 }, bg(-3), (struct fl){ -4.5, 0.125 }, -((__int128)5 << 90)));
	printf("%ld\n", outer(5, 1L, bg(2), 3L, bg(4), 5L, bg(6), 7L, bg(8), 9L, bg(10)));
	return 0;
}
