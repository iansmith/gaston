// Comparisons of pointers to distinct types compare the two addresses, as
// unsigned values: gcc 13 warns "comparison of distinct pointer types lacks a
// cast" and compiles them.
#include <stdio.h>

struct s { int a; char b; };
struct t { long x; };

int a[4];
long big[2];
char text[8];

static int count(int *p, unsigned *up, int **pp, char *c, int (*pa)[4], struct s *sp, struct t *tp, void *vp) {
	int n = 0;
	n += (p == up) << 0;
	n += (pp == p) << 1;
	n += (c == p) << 2;
	n += (pa == a) << 3;
	n += (sp != tp) << 4;
	n += (p != up) << 5;
	n += (vp <= p) << 6;
	n += (c >= pa) << 7;
	return n;
}

static int order(char *lo, long *hi) {
	int n = 0;
	n += (lo < hi) << 0;
	n += (lo <= hi) << 1;
	n += (lo > hi) << 2;
	n += (lo >= hi) << 3;
	n += (hi < lo) << 4;
	n += (hi <= lo) << 5;
	n += (hi > lo) << 6;
	n += (hi >= lo) << 7;
	n += (lo == hi) << 8;
	n += (lo != hi) << 9;
	return n;
}

int main(void) {
	struct s s;
	int *p = a;
	// Every pointer is the same address.
	printf("%#x\n", count(a, (unsigned *)a, (int **)a, (char *)a, &a, (struct s *)a, (struct t *)a, a));
	// Every pointer is another address.
	printf("%#x\n", count(a, (unsigned *)&a[1], (int **)&a[2], text, (int (*)[4])big, &s, (struct t *)big, &a[3]));
	printf("%#x %#x %#x\n", order(text, (long *)text), order(text, (long *)(text + 4)), order(text + 4, (long *)text));
	// Addresses are not signed: one with the top bit set is the larger.
	printf("%#x %#x\n", order((char *)1, (long *)-8), order((char *)-1, (long *)8));
	printf("%d %d\n", &p == p, (char *)&a[2] > &a[1] ? 1 : 0);
	for (unsigned *q = (unsigned *)a; q < &a[4]; q++)
		*q = (unsigned)(q - (unsigned *)a) + 1;
	printf("%d %d %d %d\n", a[0], a[1], a[2], a[3]);
	return 0;
}
