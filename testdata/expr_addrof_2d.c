/* Address and value of elements of two-dimensional arrays (char, long and
 * double elements), and p[i][j] through arrays of pointers.  Differences
 * are taken on char pointers only. */
#include <stdio.h>

static char gc[3][5];
static long gl[4][3];
static double gd[2][2];
static char *rows[2] = { "row0", "row1" };

static void setl(long *p, long v) { *p = v; }
static void setd(double *p, double v) { *p = v; }

int main(void)
{
	char lc[4][7];
	long ll[3][2];
	int i, j;
	long *lp;
	char **pp = rows;

	printf("%d %d\n", (int)(&gc[2][3] - &gc[0][0]), (int)(&lc[3][1] - &lc[1][6]));
	*&gc[1][2] = 'x';
	printf("%d %d %d\n", gc[1][2], gc[1][1], gc[0][2]);

	for (i = 0; i < 4; i++)
		for (j = 0; j < 3; j++)
			setl(&gl[i][j], 10 * i + j);
	for (i = 0; i < 4; i++)
		printf("%ld %ld %ld\n", gl[i][0], gl[i][1], gl[i][2]);

	for (i = 0; i < 3; i++)
		for (j = 0; j < 2; j++)
			setl(&ll[i][j], 100 * i + j);
	lp = &ll[1][0];
	printf("%ld %ld %ld\n", lp[0], lp[1], lp[2]);

	setd(&gd[1][0], 1.5);
	setd(&gd[0][1], 2.5);
	printf("%d %d %d\n", (int)(gd[1][0] * 2), (int)(gd[0][1] * 2), (int)gd[1][1]);

	printf("%c %c %c\n", rows[1][3], *&rows[0][1], pp[1][2]);
	return 0;
}
