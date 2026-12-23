/* Automatic variables with an alignment greater than that of the stack. */
#include <stdarg.h>
#include <stdio.h>
#include <string.h>

struct wide { char c; long v; } __attribute__((aligned(64)));
struct pair { int a, b; };

#define mod(p, n) ((int)((unsigned long)(p) % (n)))

static int check(const char *what, void *p, int align, int size)
{
	memset(p, 0x5a, size);
	printf("%s: %d\n", what, mod(p, align));
	return mod(p, align);
}

static void sizes(void)
{
	char pad = 1;
	_Alignas(32) char a[33];
	int between = 2;
	_Alignas(64) char b[5];
	_Alignas(4096) char c[4097];
	long after = 3;
	check("32", a, 32, sizeof a);
	check("64", b, 64, sizeof b);
	check("4096", c, 4096, sizeof c);
	printf("%d %d %ld\n", pad, between, after);
}

/* arguments on the stack are found above the frame */
static double many(int a, int b, int c, int d, int e, int f, int g, int h, int i, struct pair s,
	double d0, double d1, double d2, double d3, double d4, double d5, double d6, double d7, double d8, long last)
{
	_Alignas(64) char buf[64];
	check("many", buf, 64, sizeof buf);
	return a + b + c + d + e + f + g + h + i * 100 + s.a * 1000 + s.b * 10000 + d7 + d8 / 4 + last * 100000;
}

static long variadic(int n, ...)
{
	_Alignas(128) long buf[2] = { 1, 2 };
	va_list ap;
	long sum = 0;
	va_start(ap, n);
	while (n-- > 0)
		sum = sum * 3 + va_arg(ap, int);
	va_end(ap);
	printf("variadic: %d %ld\n", mod(buf, 128), buf[0] + buf[1]);
	return sum;
}

static double vfp(int n, ...)
{
	_Alignas(32) char buf[32];
	va_list ap;
	double sum = buf[0] = 0;
	va_start(ap, n);
	while (n-- > 0)
		sum = sum / 2 + va_arg(ap, double);
	va_end(ap);
	return sum + mod(buf, 32);
}

static struct wide by_value(struct wide w)
{
	struct wide r = w;
	printf("struct: %d %d %d\n", mod(&w, 64), mod(&r, 64), (int)sizeof r);
	w.v = 0;
	r.v++;
	return r;
}

/* with a variable length array the stack pointer moves below the frame */
static int vla(int n)
{
	_Alignas(256) char fixed[3];
	int sum = 0;
	for (int i = 1; i <= n; i++) {
		_Alignas(128) char a[i * 7];
		struct wide w[i];
		check("vla", a, 128, sizeof a);
		sum += mod(w, 64) + (int)sizeof w;
	}
	return sum + check("beside vla", fixed, 256, sizeof fixed);
}

static int recurse(int depth, char *outer)
{
	_Alignas(512) char mine[8];
	mine[0] = (char)depth;
	int r = mod(mine, 512) + (outer != 0 && mod(outer, 512));
	if (depth > 0)
		r += recurse(depth - 1, mine);
	return r * 10 + mine[0];
}

int main(void)
{
	struct wide w = { 'x', 41 };
	sizes();
	printf("%.2f\n", many(1, 2, 3, 4, 5, 6, 7, 8, 9, (struct pair){ 1, 2 }, 0, 0, 0, 0, 0, 0, 0, 7.5, 8, 6));
	printf("%ld\n", variadic(10, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10));
	printf("%.4f\n", vfp(10, 1., 2., 3., 4., 5., 6., 7., 8., 9., 10.));
	struct wide back = by_value(w);
	printf("%c %ld %ld %d\n", back.c, back.v, w.v, mod(&back, 64));
	printf("%d\n", vla(3));
	printf("%d\n", recurse(3, 0));
	return 0;
}
