int printf(const char *, ...);
enum { E = __builtin_expect(5, 0) };
static long sv = __builtin_expect(7, 1);
static char arr[__builtin_expect(3, 3)];
extern int never_defined(void);
int gv;
enum { F = __builtin_expect(5, gv), G = __builtin_expect(6.7, 1) };
static int sv2 = __builtin_expect_with_probability(-9, 1, 0.5);
int main(void) {
	int i = 0, x = 3; char c = 'a'; unsigned u = 4000000000u; long long big = 0x123456789LL; int *p = &x;
	printf("%d %d %d\n", (int)sizeof(__builtin_expect(c, 0)), (int)sizeof(__builtin_expect(x, 0)), (__builtin_expect(u, 0), -1) < 0u ? 0 : 1);
	printf("%d", (int)__builtin_expect(x, i++)); printf(" i=%d\n", i);
	printf("%ld %ld %ld\n", __builtin_expect(u, 0), __builtin_expect(big, 0), __builtin_expect(-1, 0));
	printf("%ld\n", __builtin_expect(2.9, 0));
	printf("%d %ld %d\n", E, sv, (int)sizeof arr);
	if (__builtin_expect(sizeof(int) == 4, 1)) printf("four\n"); else never_defined();
	if (__builtin_expect(!!p, 1)) printf("ptr\n");
	switch (x) { case __builtin_expect(3, 0): printf("case\n"); }
	printf("%ld", __builtin_expect_with_probability(x, i++, 0.9)); printf(" i=%d\n", i);
	printf("%d %d %d\n", F, G, (int)sv2);
	i = __builtin_expect(x > 2, 1) ? 10 : 20;
	while (__builtin_expect(i-- > 8, 1)) printf("loop ");
	printf("%d\n", i);
	return 0;
}
