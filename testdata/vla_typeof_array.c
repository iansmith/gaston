#include <stdio.h>

static int calls;
static int count(int n) { calls++; return n; }

int main(void) {
	int n = 3, m[2][3] = {{1, 2, 3}, {4, 5, 6}};
	int b[n];
	int (*v)[n] = m;
	__typeof__(b) c[2], d[n], *p = c, (*q)[2] = &c, *r[4];
	typedef __typeof__(b) pair[2];
	pair e = {};
	__typeof__(*v) f[count(2)][2];
	n = 10;
	c[1][2] = 7;
	r[1] = c;
	f[1][1][2] = 8;
	printf("%d %d %d %d\n", p[1][2], (*q)[1][2], (*r[1])[5], e[1][1]);
	printf("%d %d %d %d %d %d\n", (int)sizeof c, (int)sizeof d, (int)sizeof *q, (int)sizeof r, (int)sizeof e, (int)sizeof f);
	printf("%d %d %d\n", (int)sizeof(__typeof__(b)[2]), (int)sizeof(__typeof__(v[count(1)])[2]), (int)sizeof(__typeof__(b)[count(5)]));
	printf("%d %d\n", (*(__typeof__(b) (*)[2])m)[1][1], calls);
	return f[1][1][2] - 8;
}
