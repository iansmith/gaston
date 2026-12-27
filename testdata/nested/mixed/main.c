#include <stdio.h>
#include "mixed.h"

static int twice(int (*f)(int), int k) { return f(k) + f(k + 1); }
static void many(void (*f)(int)) { for (int i = 0; i < 6; i++) f(i); }
static void few(void (*f)(int)) { f(1); }

static long preserved(int n) {
	__label__ out;
	long a = n, b = n * 2, c = n * 3, d = n * 4, e = n * 5, f = n * 6, g = n * 7, h = n * 8, i = n * 9, j = n * 10;
	double x = n + 0.5, y = n + 1.5, z = n + 2.5;
	void leave(int k, void *arg) { if (k == *(int *)arg) goto out; a++; }
	int at = 3;
	each(10, leave, &at);
	return -1;
out:
	return a + b * 2 + c * 3 + d * 4 + e * 5 + f * 6 + g * 7 + h * 8 + i * 9 + j * 10 + (long)(x + y * 2 + z * 4);
}

int main(void) {
	long base = 7;
	double scale = 1.5;
	long f(int i, struct pair p) { base += p.a; return i + p.b * base; }
	double g(double a, float b) { return a * scale + b; }
	struct wide w(int k) { return (struct wide){ { k, base, k * base, 4 } }; }
	int seen[10] = { 0 };
	void mark(int i, void *arg) { seen[i] = i * *(int *)arg; }
	printf("%ld %ld\n", call_long(f, 6), base);
	printf("%g\n", call_double(g, 3));
	struct wide r = call_wide(w, 5);
	printf("%ld %ld %ld %ld\n", r.v[0], r.v[1], r.v[2], r.v[3]);
	int three = 3;
	each(10, mark, &three);
	printf("%d %d %ld\n", seen[9], seen[1], sink);
	printf("%d\n", with_own(4, twice));
	printf("%d %d\n", with_goto(10, many), with_goto(10, few));
	printf("%ld %ld\n", preserved(1), preserved(2));
	return 0;
}
