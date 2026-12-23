// Variable length arrays in every place a type can have one: behind pointers,
// as elements, in parameters, typedefs, casts and sizeof.
int printf(const char *, ...);
void *malloc(unsigned long);
void *memcpy(void *, const void *, unsigned long);
int memcmp(const void *, const void *, unsigned long);

// The shape of musl's lsearch.
static void *search(const void *key, void *base, unsigned long *nelp, unsigned long width,
	int (*compar)(const void *, const void *))
{
	char (*p)[width] = base;
	unsigned long n = *nelp, i;
	for (i = 0; i < n; i++)
		if (compar(key, p[i]) == 0)
			return p[i];
	*nelp = n + 1;
	return memcpy(p[n], key, width);
}
static int cmp3(const void *a, const void *b) { return memcmp(a, b, 3); }

static int trace(int n, int a[n][n]) { int s = 0; for (int i = 0; i < n; i++) s += a[i][i]; return s; }
int proto(int n, int (*)[*], int [*][n], int m[static n]);
static int cell(int n, int m, int (*a)[n][m], int i, int j) { return (*a)[i][j] + a[0][i][j]; }
static unsigned long sizes(int n, int m, short (*a)[n][m], short (**b)[n]) {
	n = m = 1;
	return sizeof a * 10000000 + sizeof *a * 10000 + sizeof (*a)[0] * 100 + sizeof **b;
}
static int calls;
static int next(void) { return ++calls; }

static int recurse(int depth) {
	int a[depth][depth + 1], (*p)[depth + 1] = a;
	for (int i = 0; i < depth; i++) for (int j = 0; j <= depth; j++) a[i][j] = depth * 100 + i * 10 + j;
	int below = depth > 1 ? recurse(depth - 1) : 0;
	return below + p[depth - 1][depth] + (int)sizeof a;
}

int main(void) {
	char table[4][3] = {"ab", "cd", "ef"};
	unsigned long n = 3;
	char *r = search("cd", table, &n, 3, cmp3);
	printf("%d %lu\n", (int)(r - table[0]), n);
	r = search("gh", table, &n, 3, cmp3);
	printf("%d %lu %s\n", (int)(r - table[0]), n, table[3]);

	int w = 5, h = 3, grid[h][w];
	for (int i = 0; i < h; i++) for (int j = 0; j < w; j++) grid[i][j] = i * w + j;
	int (*row)[w] = grid, (*end)[w] = grid + h;
	w = 100; // the types keep their size
	printf("%d %d %d\n", (int)sizeof grid, (int)sizeof grid[0], (int)sizeof *row);
	printf("%d %d %d\n", row[2][4], (*(row + 1))[1], *(*(grid + 2) + 3));
	printf("%d %d\n", (int)(end - row), (int)((char *)&grid[1] - (char *)grid));
	row++; ++row; row--; row += 1; row -= 2; row = 1 + row;
	printf("%d %d %d\n", (*row)[0], row[-1][4], row < end);

	int m[3][3] = {{1, 2, 3}, {4, 5, 6}, {7, 8, 9}};
	printf("%d %d\n", trace(3, m), cell(3, 3, &m, 1, 2));
	short cube[4][6], (*pc)[4] = 0;
	printf("%lu\n", sizes(4, 6, &cube, &pc));

	int k = 4;
	typedef short line[k];
	line l1, two[2], *pl = two;
	k = 9;
	l1[3] = 3; two[1][3] = 33;
	printf("%d %d %d %d %d\n", (int)sizeof(line), (int)sizeof l1, (int)sizeof two, l1[3], pl[1][3]);
	typeof(l1) l2; __typeof__(grid) g2;
	l2[0] = 1; g2[2][4] = 24;
	printf("%d %d %d\n", (int)sizeof l2 * l2[0], (int)sizeof g2, g2[2][4]);

	int flat[12];
	for (int i = 0; i < 12; i++) flat[i] = i;
	for (int c = 2; c < 5; c++) printf("%d ", ((int (*)[c])flat)[2][1]);
	printf("%d %d\n", (int)sizeof(int[k][2]), (int)sizeof(int (*)[k]));
	int spins = 0;
	while (sizeof(char[next()]) < 4) spins++;
	printf("%d %d\n", spins, calls);

	const int fixed[2][3] = {{1, 2, 3}, {4, 5, 6}};
	int cols = 3;
	const int (*view)[cols] = fixed;
	int q = 2, (*handler[2])(int, int (*)[*]), arr2[q][2][q];
	arr2[1][1][1] = 8;
	printf("%d %d %d %d\n", view[1][2], (int)sizeof handler, (int)sizeof arr2, arr2[1][1][1]);
	{ int q = 7, b[q], (*pb)[q] = &b; b[6] = 6; printf("%d %d\n", (int)sizeof b, (*pb)[6]); }
	printf("%d\n", recurse(4));
	for (int i = 1; i < 4; i++) { char v[i], (*pv)[i] = &v; printf("%d%d ", (int)sizeof v, (int)sizeof *pv); }
	printf("\n");
	return 0;
}
