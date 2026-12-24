#include <stdarg.h>
#include <stdio.h>

static int calls;
static int count(int n) { calls++; return n; }

static int sum(int n, ...) {
	va_list ap;
	int s = 0;
	va_start(ap, n);
	s += va_arg(ap, int (*)[count(n)])[1][0];
	s += (*va_arg(ap, __typeof__(int (*)[n])))[2] * 10;
	int (*p)[n] = va_arg(ap, int (*)[n]);
	s += p[1][2] * 100;
	s += (int)sizeof *va_arg(ap, char (*)[count(n + 1)]) * 1000;
	s += va_arg(ap, int) * 10000;
	va_end(ap);
	return s;
}

int main(void) {
	int m[2][3] = {{1, 2, 3}, {4, 5, 6}};
	char c[4];
	printf("%d\n", sum(3, m, m, m, &c, 7));
	printf("%d\n", calls);
	return 0;
}
