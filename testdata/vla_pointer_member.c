// A member that is a pointer to a variable length array, written directly:
// the member has a fixed size, and the array type has the size that its
// bound had when the structure was declared.
int printf(const char *, ...);
static int calls;
static int bound(int n) { calls++; return n; }
int main(void) {
	int n = 5;
	int a[4][5];
	for (int i = 0; i < 4; i++)
		for (int j = 0; j < 5; j++)
			a[i][j] = i * 10 + j;
	struct { int (*p)[n]; int k; } s;
	s.p = a;
	s.k = 7;
	printf("%d %d %d %d\n", (int)sizeof *s.p, s.p[1][2], (*(s.p + 3))[4], (int)sizeof s);
	n = 9; // the size is that of the declaration
	printf("%d %d %d\n", (int)sizeof *s.p, (int)((char *)(s.p + 1) - (char *)s.p), s.k);

	struct t { char c; long (*q)[bound(3)][2]; int (*r[2])[n]; } t;
	long b[2][3][2];
	for (int i = 0; i < 12; i++)
		b[i / 6][i / 2 % 3][i % 2] = 100 + i;
	int c[9] = {1, 2, 3, 4, 5, 6, 7, 8, 9};
	t.q = b;
	t.r[0] = t.r[1] = &c;
	printf("%d %d %ld %ld %d %d %d\n", calls, (int)sizeof *t.q, t.q[1][2][1], (*t.q)[1][0], (int)sizeof *t.r[1], (*t.r[1])[8], (int)sizeof t);

	union { int (*p)[n]; void *v; } u;
	u.v = c;
	printf("%d %d\n", (int)sizeof *u.p, (*u.p)[3]);
	for (int m = 1; m < 4; m++) {
		struct { int (*p)[m]; } v = { (void *)c };
		printf("%d %d ", (int)sizeof *v.p, v.p[1][0]);
	}
	printf("\n");
	return 0;
}
