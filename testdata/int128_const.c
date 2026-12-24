/* The operators of C in constant expressions of the 128-bit integer types:
   static initializers, and the places that need an integer constant. */
int printf(const char *, ...);
typedef __int128 i128;
typedef unsigned __int128 u128;
#define ONE ((u128)1)
#define BIG ((i128)0x123456789abcdef0LL << 64 | 0xfedcba9876543210ULL)
#define NEG (-BIG)
#define UMAX (~(u128)0)
#define SMIN ((i128)1 << 127)
#define SMAX (~SMIN)

static u128 u[] = {
	(ONE << 64) | 2, ONE << 127, UMAX, UMAX + 1, UMAX * UMAX, UMAX / 3, UMAX % 1000000007, UMAX >> 100, UMAX << 100,
	(u128)BIG + (u128)BIG, (u128)BIG * 3, (u128)BIG - UMAX, (u128)BIG & (UMAX >> 37), (u128)BIG | ONE << 126, (u128)BIG ^ UMAX,
	-(ONE << 70), ~(ONE << 70), +(ONE << 70), (u128)NEG / 7, (u128)NEG % 7, (u128)NEG >> 3, 1 + ONE, 5 - (ONE << 64), (u128)-1, (u128)-1L, (u128)0xffffffffffffffffUL,
	(u128)(i128)-5 >> 1, (u128)1e30, (u128)-1.5, (u128)3.9f, ONE << (ONE + 6), (ONE << 100) >> (i128)98,
};
static i128 s[] = {
	(i128)1 << 100, BIG, NEG, SMIN, SMAX, SMAX + 1, SMIN - 1, -SMIN, ~BIG, BIG * 3, NEG * 3, BIG * BIG, NEG / 7, NEG % 7, BIG / -7, BIG % -7, NEG / -7, NEG % -7,
	NEG >> 3, NEG >> 64, NEG >> 127, BIG >> 65, NEG << 3, BIG & NEG, BIG | NEG, BIG ^ NEG, BIG - NEG, NEG - BIG, BIG + NEG, SMIN / -1, SMIN % -1,
	1 + (i128)1, 1 - (i128)2, (i128)3 * -4L, (i128)0xffffffffffffffffUL, (i128)-1, (i128)(u128)-1, (i128)-1e30, (i128)1e40, 100 / (i128)7, -100 % (i128)7,
	(i128)1 << 64 >> 64, (char)BIG, (short)NEG, (long)BIG, (unsigned)NEG, (i128)(unsigned char)NEG, (i128)(signed char)BIG,
};
static int cmp[] = {
	BIG < NEG, BIG > NEG, BIG <= BIG, BIG >= NEG, BIG == BIG, BIG != BIG, NEG < 0, (u128)NEG < 0, (u128)NEG > (u128)BIG, UMAX > 0, UMAX == -1, SMIN < SMAX,
	(ONE << 64) == 0, (ONE << 64) != 0, !(ONE << 64), !!(ONE << 64), (ONE << 64) && 1, (ONE << 64) || 0, (ONE << 64) ? 7 : 8, ((i128)0) ? 7 : 8, (ONE << 64) > 0xffffffffffffffffUL,
	-1 < (u128)0, -1 < (i128)0, (i128)-1 < 0U, sizeof(BIG + 1), sizeof(1 << ONE), sizeof((char)1 + ONE), _Generic(1 + ONE, u128: 1, default: 0), _Generic(1L << ONE, long: 1, default: 0),
};
static double fp[] = { (double)BIG, (double)NEG, (double)UMAX, (float)(UMAX >> 1), (double)SMIN, (double)(ONE << 64), (float)BIG, BIG / 1e10, UMAX * 0.5, (double)(u128)1e20 };
static long l[] = { BIG >> 64, (long)(NEG >> 64), (long)(UMAX >> 65), (long)(BIG % 1000), (unsigned char)(BIG >> 60), (long)((ONE << 127) / (ONE << 100)) };
static struct { unsigned a : 5; long b : 40; i128 c; unsigned char d; } bits = { BIG, NEG, BIG * 2, BIG >> 68 };

enum { E1 = (int)(ONE << 70 >> 68), E2 = (ONE << 64) > 5, E3 = -(i128)5, E4 = (i128)1000 * 1000 * 1000 * 1000 };
static int arr[(i128)3 + 1], arr2[(ONE << 66) >> 64];
struct bf { int b : (int)((i128)2 * 3); unsigned c : (i128)7; };
_Static_assert((ONE << 100) > 0 && (i128)-1 < 0 && UMAX / UMAX == 1 && SMAX > 0 && SMIN < 0 && BIG >> 64 == 0x123456789abcdef0LL, "128-bit constants");
_Static_assert(__builtin_add_overflow_p(SMAX, (i128)1, (i128)0) && !__builtin_add_overflow_p(SMAX, (i128)-1, (i128)0) && __builtin_mul_overflow_p(UMAX, 2, (u128)0), "overflow");
static int which(int x) {
	switch (x) {
	case (int)((ONE << 66) >> 64): return 1;
	case (i128)1000 * 3: return 2;
	case -(i128)7: return 3;
	}
	return 0;
}
static void show(const char *name, u128 v) { printf("%s %016lx%016lx\n", name, (unsigned long)(v >> 64), (unsigned long)v); }
int main(void) {
	for (unsigned i = 0; i < sizeof u / sizeof u[0]; i++) show("u", u[i]);
	for (unsigned i = 0; i < sizeof s / sizeof s[0]; i++) show("s", s[i]);
	for (unsigned i = 0; i < sizeof cmp / sizeof cmp[0]; i++) printf("%d ", cmp[i]);
	printf("\n");
	for (unsigned i = 0; i < sizeof fp / sizeof fp[0]; i++) printf("%.17g ", fp[i]);
	printf("\n");
	for (unsigned i = 0; i < sizeof l / sizeof l[0]; i++) printf("%ld ", l[i]);
	printf("\n%d %ld %d ", (int)bits.a, (long)bits.b, bits.d);
	show("c", bits.c);
	printf("%d %d %d %ld %d %d %d %d\n", E1, E2, E3, (long)E4, (int)(sizeof arr / sizeof arr[0]), (int)(sizeof arr2 / sizeof arr2[0]), (int)sizeof(struct bf), (int)sizeof(enum { X = (i128)1 << 40 }));
	printf("%d %d %d %d\n", which(4), which(3000), which(-7), which(5));
	/* the same in automatic objects, computed at run time */
	volatile i128 big = BIG, neg = NEG;
	i128 r[] = { big * 3, neg / 7, neg % 7, neg >> 3, big & neg, big - neg, -big, ~big, big * big };
	i128 c[] = { BIG * 3, NEG / 7, NEG % 7, NEG >> 3, BIG & NEG, BIG - NEG, -BIG, ~BIG, BIG * BIG };
	int same = 0;
	for (unsigned i = 0; i < sizeof r / sizeof r[0]; i++) same += r[i] == c[i];
	printf("%d of %d\n", same, (int)(sizeof r / sizeof r[0]));
	return 0;
}
