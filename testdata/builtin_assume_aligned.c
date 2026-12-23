int printf(const char *, ...);
static int calls;
static char buf[64];
static char *get(void) { calls++; return buf + 16; }
static double sum(const double *v, int n) {
	const double *a = __builtin_assume_aligned(v, 16);
	double s = 0;
	for (int i = 0; i < n; i++) s += a[i];
	return s;
}
int main(void) {
	int i = 0; char *p = buf + 8; const char *cp = buf + 3;
	double vals[4] = {1, 2, 3, 4.5};
	char *q = __builtin_assume_aligned(p, 8);
	int *r = __builtin_assume_aligned(buf, 16, 4);
	printf("%d %d %d\n", (int)(q - buf), (int)((char *)r - buf), (int)sizeof(*(typeof(__builtin_assume_aligned(p, 8)))0));
	q = __builtin_assume_aligned(p + i++, 4 + 4, i++);
	printf("%d %d\n", (int)(q - buf), i);
	q = __builtin_assume_aligned(get(), 16);
	printf("%d %d\n", (int)(q - buf), calls);
	q = __builtin_assume_aligned(cp, 1);
	printf("%d %g\n", (int)(q - buf), sum(vals, 4));
	if (__builtin_assume_aligned(buf, 64) != buf) printf("moved\n");
	if (__builtin_expect(q == 0, 0)) __builtin_unreachable();
	return 0;
}
