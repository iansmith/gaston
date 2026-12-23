int printf(const char *, ...);
static int calls;
static int f(int x) { calls++; return x; }
static long g(long x) { calls++; return x; }
static double d(double x) { calls++; return x; }
static char *p(char *s) { calls++; return s; }

static int file1 = 5 ?: 7;
static int file2 = 0 ?: 7;
static int arr[3 ?: 9];
static long file3 = -1 ?: 4u;
static double file4 = 0.0 ?: 2.5;
static const char *file5 = "abc" ?: "def";

struct bits { unsigned a : 3; int b : 5; unsigned long long c : 40; };

int main(void) {
	char buf[] = "text", *np = 0;
	struct bits s = {5, -3, 0x123456789aULL};
	int i = 0, zero = 0, seven = 7;
	unsigned u = 4000000000u;
	short sh = -2;
	__int128 big = (__int128)1 << 70, none = 0;

	printf("%d %d %d %ld %g %s\n", file1, file2, (int)sizeof arr, file3, file4, file5);

	/* evaluated once */
	printf("%d", f(3) ?: f(9)); printf(" calls=%d\n", calls); calls = 0;
	printf("%d", f(0) ?: f(9)); printf(" calls=%d\n", calls); calls = 0;
	printf("%d", i++ ?: 11); printf(" i=%d\n", i);
	printf("%d", i++ ?: 11); printf(" i=%d\n", i);
	printf("%ld", g(1L << 40) ?: 5); printf(" calls=%d\n", calls); calls = 0;
	printf("%g", d(0.25) ?: 5); printf(" calls=%d\n", calls); calls = 0;
	printf("%g", d(0.0) ?: 5); printf(" calls=%d\n", calls); calls = 0;
	printf("%g", d(-0.0) ?: 7); printf(" calls=%d\n", calls); calls = 0;
	printf("%s", p(buf) ?: "none"); printf(" calls=%d\n", calls); calls = 0;
	printf("%s", p(np) ?: "none"); printf(" calls=%d\n", calls); calls = 0;

	/* the type is that of x ? x : y */
	printf("%d %d %d %d\n", (int)sizeof(sh ?: sh), (int)sizeof(seven ?: 1L), (int)sizeof(seven ?: 1.0f),
		(int)sizeof('a' ?: 'b'));
	printf("%d %d\n", (int)sizeof(*(np ?: (void *)0)), (int)sizeof(*(0 ?: np)));
	printf("%d\n", (zero ?: -1) < u);       /* unsigned comparison: 0 */
	printf("%ld\n", (long)(u ?: -1L));      /* long: 4000000000 */
	printf("%ld\n", (long)(zero ?: u));     /* unsigned: 4000000000 */
	printf("%g\n", (seven ?: 0.5) / 2);     /* double: 3.5 */
	printf("%g\n", (zero ?: 0.5) / 2);
	printf("%d\n", (sh ?: 1) / 2);
	printf("%d %d %d\n", s.a ?: 9, s.b ?: 9, (int)sizeof(s.a ?: 9));
	printf("%llx\n", (unsigned long long)(s.c ?: 9));
	printf("%d\n", (s.a ?: 0) - 6 < 0);     /* promoted to int: 1 */
	printf("%lx %lx\n", (unsigned long)((big ?: 1) >> 60), (unsigned long)(none ?: 3));

	/* nesting, constants, statement position */
	printf("%d %d %d\n", zero ?: zero ?: 4, seven ?: zero ?: 4, zero ?: seven ?: 4);
	printf("%d %d\n", zero ? 1 : zero ?: 2, (zero ?: seven) ? 3 : 4);
	printf("%d %d %d\n", 0 ?: seven, 3 ?: seven, sizeof(int) == 4 ?: seven);
	i = 0;
	i ?: f(1);
	(i += 2) ?: f(1);
	printf("i=%d calls=%d\n", i, calls);
	switch (2) { case 2 ?: 5: printf("case\n"); }
	{
		int *ip = &i, *iq = &seven;
		*(np ? ip : iq) = 1;
		*(ip ?: iq) += 40;
		printf("%d %d\n", i, seven);
	}
	return 0;
}
