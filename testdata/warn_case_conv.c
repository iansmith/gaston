/* A case label is converted to the promoted type of the expression of its
   switch, and gcc 13 warns where that changes the value, as of any constant
   (-Woverflow). See TestCaseConversionWarning. */
enum e { A };
enum n { N = -1 };
struct s { int b : 3; unsigned u : 32; long w : 40; unsigned long v : 40; unsigned long q; } x;
int a1(int c) { switch (c) { case 0x100000000: return 1; } return 0; }
int a2(int c) { switch (c) { case 0x80000000: return 1; } return 0; }
int a3(int c) { switch (c) { case 4294967295: return 1; } return 0; }
int a4(int c) { switch (c) { case 1L << 40: return 1; } return 0; }
int a5(int c) { switch (c) { case 'a' * 100000000L: return 1; } return 0; }
int a6(int c) { switch (c) { case -0x100000001: return 1; } return 0; }
int a7(int c) { switch (c) { case 1 ? 0x100000003 : 2: return 1; } return 0; }
int a8(int c) { switch (c) { case (int)0x100000003: return 1; } return 0; }
int a9(int c) { switch (c) { case 18446744073709551615u: return 1; } return 0; }
int b1(char c) { switch (c) { case 'a': return 1; } return 0; }
int b2(signed char c) { switch (c) { case 0x100000001: return 1; } return 0; }
int b3(short c) { switch (c) { case 0x100000001: return 1; } return 0; }
int c1(unsigned c) { switch (c) { case -1: return 1; } return 0; }
int c2(unsigned c) { switch (c) { case -1L: return 1; } return 0; }
int c3(unsigned c) { switch (c) { case 0x1ffffffffL: return 1; } return 0; }
int c4(unsigned c) { switch (c) { case 0x1ffffffffUL: return 1; } return 0; }
int c5(unsigned c) { switch (c) { case -0x80000001L: return 1; } return 0; }
int c6(unsigned c) { switch (c) { case -0x80000000L: return 1; } return 0; }
int d1(long c) { switch (c) { case 18446744073709551615u: return 1; case 0x7fffffffffffffff: return 2; } return 0; }
int d2(unsigned long c) { switch (c) { case -1: return 1; } return 0; }
int d3(long c) { switch (c) { case (__int128)1 << 70: return 1; } return 0; }
int d4(long long c) { switch (c) { case (__int128)1 << 70: return 1; } return 0; }
int d5(__int128 c) { switch (c) { case 0x7fffffffffffffff: return 1; case (__int128)-1 << 70: return 2; } return 0; }
int e1(enum e c) { switch (c) { case 0x100000001: return 1; case A: return 2; } return 0; }
int e2(enum n c) { switch (c) { case 0x100000000: return 1; case N: return 2; } return 0; }
int e3(int c) { switch (c) { case A: return 1; case N: return 2; } return 0; }
int f1(void) { switch (x.b) { case 0x100000001: return 1; } return 0; }
int f2(void) { switch (x.u) { case 0x100000001: return 1; } return 0; }
int f3(void) { switch (x.w) { case 1L << 41: return 1; } return 0; }
int f4(void) { switch (x.v) { case 1L << 41: return 1; } return 0; }
int f5(void) { switch (x.w) { case 1L << 39: return 1; } return 0; }
int f6(void) { switch (x.q) { case -5: return 1; } return 0; }
int g1(int c) { switch (c) { case 1 ... 0x100000005: return 1; } return 0; }
int g2(int c)
{
	switch (c) {
	case 0x100000001:
		return 1;
	case 0x200000002
		... 0x200000003: return 2;
	case 3 +
		0x300000003:
		return 3;
	default:
		return 0;
	}
}
int h1(int c) { return ({ switch (c) { case 0x100000000: c = 1; } c; }); }
int h2(int c) { return sizeof(({ switch (c) { case 0x100000000: c = 1; } c; })); }
int h3(void) { switch (0) { case 0x100000000: return 1; } return 0; }
int h4(void) { if (0) switch (0) { case 0x100000001: return 1; } return 0; }
#define BIG 0x100000000
int h5(int c) { switch (c) { case BIG: return 1; case BIG + 7: return 2; } return 0; }
