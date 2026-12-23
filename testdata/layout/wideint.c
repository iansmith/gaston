/* 128-bit division, and objects too large for a size in bits. */
int printf(const char *, ...);
typedef unsigned __int128 u128;
typedef __int128 i128;
#define HUGE ((1L << (8 * sizeof(unsigned long) - 2)) - 256)
struct huge { short buf[HUGE]; int a, b; };
union hugeu { int a; char buf[HUGE]; };
u128 gu;
static void p(u128 v) { printf("%lx:%lx ", (long)(v >> 64), (long)v); }
static u128 mk(unsigned long hi, unsigned long lo) { return (u128)hi << 64 | lo; }

int main(void)
{
	unsigned long w[7] = {0, 1, 7, 0xffffffffffffffff, 0x8000000000000000, 1000000007, 0x123456789abcdef};
	int i, j, k, c = 3;
	unsigned long sum = 0;
	for (i = 0; i < 7; i++) for (j = 0; j < 7; j++) for (k = 1; k < 7; k++) {
		u128 a = mk(w[i], w[j]), b = mk(w[(i + k) % 7], w[k]), q = a / b, r = a % b;
		i128 sa = a, sb = b, sq = sa / sb, sr = sa % sb;
		sum = sum * 31 + (unsigned long)(q >> 64) + (unsigned long)q * 3 + (unsigned long)(r >> 64) * 5 + (unsigned long)r * 7;
		sum = sum * 31 + (unsigned long)(sq >> 64) + (unsigned long)sq * 3 + (unsigned long)(sr >> 64) * 5 + (unsigned long)sr * 7;
		if (q * b + r != a || sq * sb + sr != sa) printf("wrong %d %d %d\n", i, j, k);
	}
	printf("%lx\n", sum);
	gu = 100; gu /= c; p(gu); gu = 100; gu %= 7; p(gu); gu = 0; gu /= 1; p(gu); p((i128)-100 / 7); p((i128)-100 % 7); printf("\n");
	printf("%lx %lx %lx\n", (unsigned long)sizeof(union hugeu), (unsigned long)sizeof(struct huge), (unsigned long)&((struct huge *)0)->b);
	return 0;
}
