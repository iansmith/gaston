/* Ranges that are larger than what is worth one store or one entry each, and
   initializers that override a part of one. */
int printf(const char *, ...);
struct p { int x, y; };
static unsigned char t[65536] = { [0 ... 65535] = 1, [100 ... 199] = 2, [150] = 9, [0] = 3, [65535] = 4 };
static struct p sp[4096] = { [0 ... 4095] = { 3, 4 }, [7].y = 5, [4000 ... 4095].x = 6 };
static char big[1 << 24] = { [0 ... (1 << 24) - 1] = 1, [1 << 20 ... (1 << 21) - 1] = 2 };
static long gaps[] = { [5 ... 9] = -1, [100000 ... 199999] = 7, [50] = 1, [150000] = 0, 8 };
static int g1, g2;
static int *ptrs[1000] = { [0 ... 999] = &g1, [10 ... 989] = &g2, [500] = 0 };
static double fp[300] = { [0 ... 299] = 0.5, [100 ... 199] = 1.5, [150] = 2.5 };
static const char *str[100] = { [0 ... 99] = "same", [50] = "other" };
static short mid[10] = { 1, 2, [3 ... 6] = 5, 9, [4 ... 5] = 6, [0 ... 1] = 7 };
union u { int i; long l; };
struct w { int k; union u u; };
static struct p ms[5000] = { [0 ... 4999].x = 7, [10 ... 4989].y = 8, [100].x = 9, [4000 ... 4999] = { 1 }, [4500 ... 4999].y = 2 };
static char rows[2000][4] = { [0 ... 1999] = "abc", [0 ... 999][1] = 'x', [500 ... 1499][2] = 'y', [700] = "q" };
static struct w mw[3000] = { [0 ... 2999].u.l = -1, [1000 ... 1999].u.i = 5, [1500 ... 2499].k = 3, [1600].u.l = 4 };
int main(void) {
	long s = 0;
	for (int i = 0; i < 65536; i++) s += t[i];
	printf("%ld %d %d %d %d %d %d\n", s, t[0], t[99], t[100], t[150], t[200], t[65535]);
	s = 0;
	for (int i = 0; i < 4096; i++) s += sp[i].x * 3 + sp[i].y;
	printf("%ld %d %d %d\n", s, sp[7].y, sp[3999].x, sp[4000].x);
	s = 0;
	for (int i = 0; i < 1 << 24; i++) s += big[i];
	printf("%ld\n", s);
	s = 0;
	for (unsigned i = 0; i < sizeof gaps / sizeof gaps[0]; i++) s += gaps[i] * (i % 7 + 1);
	printf("%ld %d %ld %ld %ld %ld\n", s, (int)(sizeof gaps / sizeof gaps[0]), gaps[4], gaps[50], gaps[150000], gaps[150001]);
	int n1 = 0, n2 = 0, same = 0;
	for (int i = 0; i < 1000; i++) n1 += ptrs[i] == &g1, n2 += ptrs[i] == &g2;
	for (int i = 0; i < 100; i++) same += str[i] == str[0];
	printf("%d %d %d %s %s\n", n1, n2, same, str[99], str[50]);
	double d = 0;
	for (int i = 0; i < 300; i++) d += fp[i];
	printf("%g\n", d);
	for (int i = 0; i < 10; i++) printf("%d ", mid[i]);
	printf("\n");

	/* automatic: the value is computed once and stored by a loop */
	int calls = 0;
	int a[20000] = { [0 ... 19999] = ++calls, [5000 ... 14999] = ++calls + 10, [7] = 100 };
	s = 0;
	for (int i = 0; i < 20000; i++) s += a[i];
	printf("%ld %d %d %d %d calls %d\n", s, a[0], a[7], a[5000], a[19999], calls);
	double da[1000] = { [0 ... 999] = calls / 4.0 };
	__int128 wa[100] = { [0 ... 99] = (__int128)calls << 70 };
	char *pa[50] = { [0 ... 49] = (char *)str[calls] };
	struct p sa[300] = { [0 ... 299] = { ++calls, ++calls }, [100].y = -1 };
	d = 0;
	for (int i = 0; i < 1000; i++) d += da[i];
	s = 0;
	for (int i = 0; i < 100; i++) s += (long)(wa[i] >> 70);
	for (int i = 0; i < 50; i++) s += pa[i] == str[2];
	for (int i = 0; i < 300; i++) s += sa[i].x * 1000 + sa[i].y;
	printf("%g %ld calls %d\n", d, s, calls);

	/* designators after the range: the elements are initialized one by one
	   in the compiler, and still by one value and one loop */
	int k = 40, m = 50;
	struct p ma[3000] = { [0 ... 2999].y = ++k, [1000 ... 1999].x = ++m, [1500] = { 5 }, [2 ... 3].y = 0 };
	char mr[2000][4] = { [0 ... 1999] = "abc", [0 ... 999][1] = 'x', [500 ... 1499][2] = ++k, [700] = "q" };
	struct w mu[3000] = { [0 ... 2999].u.l = -(long)++m, [1000 ... 1999].u.i = 5, [1500 ... 2499].k = 3, [1600].u.l = 4 };
	long s1 = 0, s2 = 0, s3 = 0, s4 = 0, s5 = 0, s6 = 0;
	for (int i = 0; i < 5000; i++) s1 += ms[i].x * 3 + ms[i].y * (i % 5 + 1);
	for (int i = 0; i < 3000; i++) s2 += ma[i].x * 3 + ma[i].y * (i % 5 + 1);
	for (int i = 0; i < 2000; i++) for (int j = 0; j < 4; j++) s3 += rows[i][j] * (j + 1), s4 += mr[i][j] * (j + 1);
	for (int i = 0; i < 3000; i++) s5 += mw[i].k + mw[i].u.l % 1000 * (i % 3 + 1), s6 += mu[i].k + mu[i].u.l % 1000 * (i % 3 + 1);
	printf("%ld %ld %ld %ld %ld %ld k %d m %d\n", s1, s2, s3, s4, s5, s6, k, m);
	printf("%d,%d %d,%d %d,%d %d %d %ld %ld %ld\n", ms[100].x, ms[100].y, ma[1500].x, ma[1500].y, ma[2].x, ma[2].y, rows[700][1], mr[600][2],
		mw[1600].u.l, mu[1000].u.l, mu[2999].u.l);
	return 0;
}
