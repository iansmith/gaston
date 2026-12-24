#include <stdio.h>

static int calls;
static int count(int n) { calls++; return n; }

static int vars(int n) {
	__typeof__(int[count(n)]) a, b, *p = &a;
	const __typeof__(short[n][2]) c = {};
	__typeof__(char[n]) d = {}, e[2] = {};
	n = 100;
	a[1] = 5;
	b[1] = 6;
	return (int)(sizeof a + sizeof b + sizeof *p + sizeof c + sizeof d + sizeof e) * 100 + (*p)[1] + b[1] + d[0] + e[1][0] + c[1][1];
}

static int types(int n) {
	typedef __typeof__(int[count(n)]) row;
	row a, b[2];
	__typeof__(__typeof__(char[n + 1]) *) q = 0;
	n = 50;
	return (int)(sizeof a + sizeof b + sizeof *q);
}

static int casts(int n, void *v) {
	int m = (*(__typeof__(int (*)[count(n)]))v)[2];
	m += ((__typeof__(int[count(n)]) *)v)[1][0] * 10;
	m += (*(__typeof__(int (*)[n])){v})[1] * 1000;
	return m + (int)sizeof(__typeof__(int[count(n)])) + (int)sizeof(__typeof__(int[n])[2]);
}

static int members(int n, int (*a)[n]) {
	struct { char c; __typeof__(int (*)[count(n)]) p; __typeof__(int[n]) *q[2]; } s = {'x', a, {a, a + 1}};
	return s.p[1][1] * 1000 + (*s.q[1])[0] * 100 + (int)sizeof *s.p + (int)sizeof *s.q[0];
}

static int loops(int n) {
	int sum = 0;
	for (__typeof__(int[n]) a = {}; a[0] < n; a[0]++)
		sum += (int)sizeof a;
	for (int i = 1; i < n; i++) {
		__typeof__(char[i]) c;
		sum += (int)sizeof c;
	}
	return sum;
}

/* In parameter lists. */
static int row(int n, __typeof__(int[count(n)]) *a) { n = 0; return a[1][1] + (int)sizeof *a; }
static int flat(int n, __typeof__(int[count(n)]) a) { return a[2]; }
static int sized(int n, int (*a)[sizeof(char[n])]) { n = 0; return a[1][1] + (int)sizeof *a; }
static int twice(int n, int (*a)[sizeof(char[n]) / 2], char b[sizeof(int (*)[n])]) { return (int)sizeof *a + (int)sizeof b; }
static int old(n, a) int n; __typeof__(int[n]) *a; { return a[1][0] + (int)sizeof *a; }
int proto(int n, __typeof__(int[n]) *a, int b[sizeof(int[n])]);

int main(void) {
	int m[2][3] = {{1, 2, 3}, {4, 5, 6}};
	printf("vars %d, calls %d\n", vars(3), calls);
	printf("types %d, calls %d\n", types(4), calls);
	printf("casts %d, calls %d\n", casts(3, m), calls);
	printf("members %d, calls %d\n", members(3, m), calls);
	printf("loops %d\n", loops(4));
	printf("row %d, calls %d\n", row(3, m), calls);
	printf("flat %d, calls %d\n", flat(3, m[1]), calls);
	printf("sized %d, twice %d, old %d\n", sized(3, m), twice(6, m, "x"), old(3, m));
	{
		int proto(int n, __typeof__(int[n]) *a, int b[sizeof(int[n])]);
		printf("proto %d\n", proto(3, m, m[0]));
	}
	return 0;
}

int proto(int n, __typeof__(int[n]) *a, int b[sizeof(int[n])]) { return a[1][2] * 10 + b[2]; }
