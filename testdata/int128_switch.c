/* A switch on a value of a 128-bit type: the case constants are 128-bit
   constants, of which some have no 64-bit form. */
int printf(const char *, ...);
typedef __int128 i128;
typedef unsigned __int128 u128;
#define TOP ((i128)1 << 64)
static int f(i128 x) {
	switch (x) {
	case 1: return 1;
	case -2: return 2;
	case 0x7fffffffffffffffL: return 3;
	case TOP | 1: return 4;
	case TOP - 2: return 5;
	case -TOP: return 6;
	case (i128)1 << 126: return 7;
	case 0xffffffffffffffffUL: return 8;
	case -(TOP << 62): case -(TOP << 62) + 3: return 9;
	case 'a': return 10;
	default: return -1;
	case 0: return 11;
	}
}
static int g(u128 x) {
	int n = 0;
	switch (x) {
	case 5: n += 1;
	case ~(u128)0: n += 10; break;
	case (u128)-2L: n += 100; break;
	case (u128)1 << 127: n += 1000;
	case 0xfffffffffffffffeUL: n += 10000; break;
	case (unsigned char)255 + 1: n += 100000;
	}
	return n;
}
static int h(int x) {
	/* converted to the type of the controlling expression */
	switch (x) { case (i128)3: return 1; case -(i128)4: return 2; case (u128)5 << 1: return 3; }
	return 0;
}
int main(void) {
	i128 xs[] = { 1, -2, 0x7fffffffffffffffL, TOP | 1, TOP - 2, -TOP, (i128)1 << 126, 0xffffffffffffffffUL, -(TOP << 62), -(TOP << 62) + 3, -(TOP << 62) + 4, 'a', 0,
		TOP + 2, -1, TOP, 2, -TOP - 2, (i128)1 << 62, TOP * 5 + 1 };
	for (unsigned i = 0; i < sizeof xs / sizeof xs[0]; i++) printf("%d ", f(xs[i]));
	printf("\n");
	u128 us[] = { 5, ~(u128)0, (u128)-2L, (u128)1 << 127, 0xfffffffffffffffeUL, 256, 6, (u128)1 << 64 | 5, 0 };
	for (unsigned i = 0; i < sizeof us / sizeof us[0]; i++) printf("%d ", g(us[i]));
	printf("\n%d %d %d %d\n", h(3), h(-4), h(10), h(4));
	return 0;
}
