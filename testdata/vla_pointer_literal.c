/* A compound literal whose type is a pointer to a variable length array
   (gcc.c-torture/compile/pr54552-1.c): the bounds in its type name are
   evaluated each time, and the literal is an lvalue. */
int printf(const char *, ...);
static int count;
static int bump(void) { return ++count; }
static int row(int n, int a[][n], int r) {
	int (*p)[n] = (int (*)[n]){a};
	int (*q)[n] = (int (*)[n]){a} + r;
	return (*q)[n - 1] + (int)(q - p) * 100 + (int)sizeof(*(int (*)[n]){a});
}
static long sizes(int n) {
	long s = 0;
	for (int i = 0; i < 3; i++)
		s = s * 100 + (long)sizeof(*(char (*)[n + bump()]){0});
	return s;
}
static long pr54552(void) {
	unsigned n = 10;
	typedef double T[n];
	double (*d)[n] = (double (*)[n])((unsigned char (*)[sizeof(T)]){0});
	return (long)sizeof(*(unsigned char (*)[sizeof(T)]){0}) + (d == 0);
}
static int lvalue(int n, int a[][n]) {
	int (**pp)[n] = &(int (*)[n]){a}; /* the literal is an object */
	(*pp)++;
	int last = (**pp)[n - 1];
	(int (*)[n]){a} = a + 2;
	return last * 100 + (*(int (*(*)[2])[n]) & (int (*[2])[n]){a, a + 1})[1][0][0];
}
int main(void) {
	int g[3][4];
	for (int i = 0; i < 12; i++) g[i / 4][i % 4] = i;
	printf("%d %d %ld %d %ld %d\n", row(4, g, 2), row(4, g, 0), sizes(5), count, pr54552(), lvalue(4, g));
	return 0;
}
