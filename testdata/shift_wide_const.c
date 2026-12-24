/* A constant shifted by a constant count that is the width of its type or
   more, which C leaves undefined: gcc 13 folds it, to 0 or, for a negative
   value shifted right, to -1, and takes the result as an enumerator, a
   bit-field width, a case label, in _Static_assert and in a static
   initializer. Expected output from gcc 13 on AArch64, the same with -O2:
   see TestWideShiftConstant. */
#include <stdio.h>
enum e1 { A1 = 1 << 32 };
enum e2 { A2 = 1 >> 40 };
enum e3 { A3 = -1 >> 40 };
enum e4 { A4 = 1LL << 64 };
enum e5 { A5 = -1LL >> 70 };
enum e6 { A6 = 1u << 32 };
enum e7 { A7 = 5 << 33 };
enum e8 { A8 = (1 << 32) + 7 };
enum e9 { A9 = 0x80000000u >> 32 };
enum e10 { A10 = -8 >> 32 };
enum e11 { A11 = 1 << 31 };
enum e12 { A12 = 3 << 31 };
enum e13 { A13 = 1 << 63 };
enum e14 { A14 = 1L << 63 };
enum e15 { A15 = 2L << 63 };
enum e16 { A16 = 1LL << 127 };
enum e17 { A17 = (__int128)1 << 127 == 0 };
enum e18 { A18 = (__int128)1 << 128 == 0 };
enum e19 { A19 = (unsigned char)1 << 32 };
enum e20 { A20 = 1 << 64 };
enum e21 { A21 = 1 << 100 };
enum e22 { A22 = 1 << 2147483647 };
enum e23 { A23 = 1 << 2147483647L };
enum e24 { A24 = -7 >> 2147483647u };
enum e25 { A25 = 0 ? 1 << 32 : 2, A26 = 1 || 1 << 32, A27 = sizeof(1 << 32) };
enum e28 { A28 = (__int128)-1 >> 200 == -1, A29 = (unsigned __int128)-1 >> 128 == 0 };
static int g12 = ((__int128)5 << 130) + 3;
struct s1 { int m : (1 << 32) + 3; };
struct s2 { int m : (1 >> 32) + 3; };
struct s3 { int m : (-1 >> 32) + 4; };
_Static_assert((1 << 32) == 0, "zero");
_Static_assert((-1 >> 32) == -1, "sign");
_Static_assert((1u << 32) == 0, "zero");
_Static_assert((1LL << 64) == 0, "zero");
int g1 = 1 << 32;
int g2 = 1 >> 40;
int g3 = -1 >> 40;
long g4 = 1LL << 64;
long g5 = -1LL >> 70;
unsigned g6 = 1u << 32;
unsigned g7 = 0xffffffffu >> 32;
int g8 = (1 << 32) + 7;
int g9[] = { 1 << 32, 2 << 33, -1 >> 32, 5 };
int ga[4] = { [(1 << 32) + 1] = 9 };
static long g10 = 1L << 64;
unsigned char g11 = 1 << 32;
int f(int x)
{
	switch (x) {
	case 1 << 32: return 10;
	case (-1 >> 32) + 3: return 20;
	case (1LL << 64) + 5: return 30;
	}
	return 0;
}
static void expressions(void)
{
	int y; long l; unsigned u;
	y = 1 << 32; printf("%d ", y);
	y = 1 >> 40; printf("%d ", y);
	y = -1 >> 40; printf("%d ", y);
	l = 1LL << 64; printf("%ld ", l);
	l = -1LL >> 70; printf("%ld ", l);
	u = 5u << 32; printf("%u ", u);
	u = 0xffffffffu >> 33; printf("%u ", u);
	y = (1 << 32) + 1; printf("%d ", y);
	y = 0 ? 1 << 32 : 2; printf("%d ", y);
	int v[] = { 1 << 32, -1 >> 32 }; printf("%d %d ", v[0], v[1]);
	const int c = 1 << 33; printf("%d ", c);
	y = (char)1 << 32; printf("%d ", y);
	y = 1 << 32 >> 32; printf("%d\n", y);
}
int main(void)
{
	static int l1 = 1 << 32;
	static int l2 = -1 >> 33;
	struct s1 v1; struct s2 v2; struct s3 v3;
	v1.m = -1; v2.m = -1; v3.m = -1;
	printf("%d %d %d %d %d %u %d %d %u %d\n", A1, A2, A3, (int)A4, (int)A5, A6, A7, A8, A9, A10);
	printf("%u %u %lu %lu %lu %d %d %d\n", (unsigned)A11, (unsigned)A12, (unsigned long)A13, (unsigned long)A14, (unsigned long)A15, (int)A16, A17, A18);
	printf("%d %d %d %d %d %d\n", A19, A20, A21, A22, A23, A24);
	printf("%d %d %d\n", (int)sizeof(struct s1), v1.m, v2.m + v3.m);
	printf("%d %d %d %ld %ld %u %u %d\n", g1, g2, g3, g4, g5, g6, g7, g8);
	printf("%d %d %d %d %d %d %d %d\n", g9[0], g9[1], g9[2], g9[3], ga[0], ga[1], (int)g10, g11);
	printf("%d %d %d %d\n", f(0), f(2), f(5), l1 + l2);
	printf("%d %d %d %d %d %d\n", A25, A26, (int)A27, A28, A29, g12);
	expressions();
	return 0;
}
