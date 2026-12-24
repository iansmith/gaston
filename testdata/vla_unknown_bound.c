/* An array of unknown bound of variable length arrays is an incomplete type
   that a pointer points to: "int (*a)[][n]" (gcc.c-torture/compile/pr94621.c). */
int printf(const char *, ...);
struct S { int c, e[]; };
static inline int foo(struct S *m, int r, int c) {
	int (*a)[][m->c] = (int (*)[][m->c])&m->e;
	return (*a)[r][c];
}
static int sum(int n, int rows, int (*a)[][n]) {
	int s = 0;
	for (int i = 0; i < rows; i++)
		for (int j = 0; j < n; j++)
			s += (*a)[i][j] * (i + 1);
	return s + (int)sizeof((*a)[0]) + (int)sizeof(**a);
}
static int viaptr(int n, int (*row)[n]) {
	int (*a)[][n] = (int (*)[][n])row;
	int (*b)[][n] = a;
	return (*b)[1][n - 1] + (int)((*a)[1] - (*a)[0]) + (int)(&(*a)[2] - &(*a)[0]);
}
extern int ext[][3];
int ext[][3] = {{1, 2, 3}, {4, 5, 6}};
int main(void) {
	static struct { int c, e[12]; } obj = {3, {0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}};
	int grid[4][3];
	for (int i = 0; i < 12; i++) grid[i / 3][i % 3] = i * 2;
	printf("%d %d %d\n", foo((struct S *)&obj, 0, 0), foo((struct S *)&obj, 2, 1), foo((struct S *)&obj, 3, 2));
	printf("%d %d\n", sum(3, 4, (int (*)[][3])grid), viaptr(3, grid));
	return 0;
}
