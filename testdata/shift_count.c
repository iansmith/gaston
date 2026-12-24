/* Shifts by the width of the type or more, in constant expressions: the bits
   are shifted out one by one. (Elsewhere the count is what the machine
   makes of it, and gcc -O2 has yet other values.) */
int printf(const char *, ...);
int left[] = { 1 << 32, 7 << 40, -1 << 32, (short)-5 << 33 };
int right[] = { 1 >> 32, -1 >> 32, 0x7fffffff >> 100, -7 >> 64 };
unsigned uleft = 1u << 32, uright = 0xffffffffu >> 32;
long lleft = 1L << 64, lright = -1L >> 64, big = 1L << 4294967296;
unsigned long ulright = ~0ul >> 64;
__int128 wide[] = { (__int128)1 << 128, (__int128)-1 >> 128, (__int128)1 << (__int128)200, 1 << (__int128)33 };
enum { A = 1 << 33, B = -9 >> 33, C = (3 << 31) == -2147483647 - 1 };
struct s { int f : (1 << 32) + 3; };
int at[3] = { [1 << 32] = 5, 6 };
_Static_assert(1 << 32 == 0 && -1 >> 40 == -1, "");

int sw(int a)
{
	switch (a) {
	case 1 << 32: return 1;
	case (-1 >> 32) - 1: return 2;
	}
	return 3;
}

int main(void)
{
	static int in = -3 >> 32;
	int bound[(1 << 32) + 4];
	struct s s = { 3 };
	for (int i = 0; i < 4; i++)
		printf("%d %d %d %d\n", left[i], right[i], (int)wide[i], (int)(wide[i] >> 64));
	printf("%u %u %ld %ld %ld %lu\n", uleft, uright, lleft, lright, big, ulright);
	printf("%d %d %d %d %d %d\n", A, B, C, s.f, at[0], at[1]);
	printf("%d %d %d %d %d\n", sw(0), sw(-2), sw(1), in, (int)sizeof bound);
	printf("%d %d %d\n", 1 << 32, -1 >> 33, (1 << 32) + 1);
	return 0;
}
