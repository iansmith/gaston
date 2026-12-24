#include <stdio.h>

static int rows(int n, int (*m)[n]) {
	int b[n];
	struct {
		char c;
		__typeof__(m) p;
		__typeof__(m[0]) *q[2];
		__typeof__(&b) r;
		int (*(*get)(void))[n];
	} s = {'x', m, {m, m + 1}, &b, 0};
	union { __typeof__(b) *p; int k; } u = {s.p + 1};
	(*s.r)[n - 1] = 9;
	struct node { struct node *next; __typeof__(b) *p; } two = {0, m + 1}, one = {&two, m};
	return s.p[1][0] * 1000 + (*s.q[1])[1] * 100 + (*u.p)[2] * 10 + b[n - 1] + (*one.next->p)[0] +
		(int)(sizeof *s.p + sizeof *s.q[0] + sizeof *s.r + sizeof *u.p) + (s.get != 0);
}

int main(void) {
	int m[2][3] = {{1, 2, 3}, {4, 5, 6}};
	printf("%d\n", rows(3, m));
	return 0;
}
