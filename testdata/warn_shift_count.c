/* -Wshift-count-overflow and -Wshift-count-negative: gcc 13 warns where the
   count of a shift is an integer constant that is negative or not less than
   the width of the promoted left operand, and not where the shift is not
   evaluated. Every line here has the warnings of gcc 13, or none: see
   TestShiftCountWarning. */
#include <limits.h>
#define BIT(n) (1u << (n))
#define SHL(a, n) ((a) << (n))
#define TOP(t) ((t)1 << (sizeof(t) * CHAR_BIT - 1))
#define OVER(t) ((t)1 << (sizeof(t) * CHAR_BIT))
#define SAFE(a, n) ((n) < 32 ? (a) << (n) : 0)
#define HI32(x) (sizeof(x) > 4 ? (x) >> 32 : 0)
#define ROTL(x, n) (((x) << (n)) | ((x) >> (32 - (n))))
int x, y; long l; unsigned u;
int a4 = 0 ? 1 << 32 : 2;
int a5 = sizeof(1 << 32);
int x, y; unsigned u; long l; unsigned long ul; char c; short s; _Bool b; long long ll; __int128 w; unsigned char uc;
enum { Z0 = 0, ONE, N32 = 32, M1 = -1 };
static const int c32 = 32;
struct bf { int f : 5; unsigned g : 3; long h : 40; } bf;
void counts(int p)
{
	y = x << 32;
	y = x >> 32;
	y = x << 31;
	y = x << 33;
	y = x << -1;
	y = x >> -1;
	y = x << 64;
	y = l << 63;
	y = l << 64;
	y = l >> 64;
	y = l << 65;
	y = ul >> 64;
	y = ll << 64;
	y = c << 8;
	y = c << 31;
	y = c << 32;
	y = c >> 32;
	y = s << 16;
	y = s << 32;
	y = b << 1;
	y = b << 32;
	y = uc >> 8;
	y = uc >> 32;
	y = u << 32;
	y = u >> 32u;
	y = u >> 32L;
	y = x << 32LL;
	y = x << (31 + 1);
	y = x << N32;
	y = x << M1;
	y = x << c32;
	y = x << sizeof(int) * 8;
	y = x << (char)32;
	y = x << (0, 32);
	y = 1 << 32;
	y = 1 << 31;
	y = 1LL << 64;
	y = 1u << 32;
	y = 1ul << 64;
	y = 1 >> 32;
	y = 0 << 32;
	y = -1 << 32;
	y = 'a' << 32;
	y = Z0 << 32;
	y = w << 127;
	y = w << 128;
	y = w >> 128;
	y = w << -1;
	y = bf.f << 5;
	y = bf.f << 32;
	y = bf.g >> 3;
	y = bf.g >> 32;
	y = bf.h << 40;
	y = bf.h << 63;
	y = bf.h << 64;
	x <<= 32;
	x >>= 32;
	x <<= -1;
	x >>= -1;
	c <<= 8;
	c <<= 32;
	c >>= 8;
	c >>= 32;
	s <<= 16;
	s <<= 32;
	l <<= 64;
	l >>= 32;
	uc >>= 8;
	bf.f <<= 5;
	bf.f <<= 32;
	bf.h <<= 40;
	bf.h <<= 64;
	b <<= 1;
	b <<= 32;
	w <<= 128;
	y = sizeof(x << 32);
	y = _Alignof(x << 32);
	__typeof__(x << 32) t;
	y = 1 ? 2 : x << 32;
	y = 0 ? x << 32 : 2;
	y = 0 ? 2 : x << 32;
	y = p ? 2 : x << 32;
	y = 0 && x << 32;
	y = 1 || x << 32;
	y = 1 && x << 32;
	y = p && x << -1;
	if (0) y = x << 32;
	y = x << (1 ? 32 : p);
	y = x << ~0;
	y = x << 0x100000020;
	y = x << 0xffffffffffffffff;
	y = x << -0x7fffffffffffffff;
	y = x << (unsigned)-1;
	y = x << (1 << 5);
	y = x << (32 >> 0);
	y = (x << 32) << 32;
	y = x << 32 >> 32;
	y = x >> 31 >> 1;
	y = (long)x << 32;
	y = (char)x << 32;
	y = (x + 0L) << 32;
	y = (x + 0L) << 64;
	y = (x, l) << 64;
	y = (p ? x : l) << 32;
	y = (p ? x : l) << 64;
	y = (p ? x : c) << 32;
	y = -x << 32;
	y = ~c << 32;
	y = !l << 32;
	y = (l == 0) << 32;
	y = (l && 1) << 32;
	y = sizeof(x) << 64;
	y = sizeof(x) << 63;
	y = __builtin_expect(x, 0) << 32;
	y = __builtin_expect(x, 0) << 64;
	y = (enum { A, B })x << 32;
	y = (unsigned short)x << 32;
	y = x << '\40';
	y = x << L'\40';
	y = x << (_Bool)32;
}

void places(int p)
{
	int l1 = 1 << 32;
	int l2[2] = { p << 32, 1 ? 1 : p << 32 };
	y = BIT(31);
	y = BIT(32);
	y = SHL(x, 32);
	y = SHL(l, 32);
	y = TOP(int);
	y = OVER(int);
	y = OVER(long) != 0;
	y = SAFE(x, 32);
	y = SAFE(x, 40);
	y = HI32(x);
	y = HI32(l);
	u = ROTL(u, 0);
	u = ROTL(u, 32);
	u = ROTL(u, 5);
	y = x << CHAR_BIT * sizeof(int);
	y = x >> (INT_MAX - INT_MAX + 32);
	y = x << INT_MIN;
	y = x << UINT_MAX;
	y = x << LONG_MIN;
	y = sizeof(int) == 4 ? x : x >> 32;
	y = sizeof(long) == 4 ? l >> 16 >> 16 : l >> 32;
	y = sizeof(int) > 4 && x >> 32;
	if (sizeof(int) > 4) y = x >> 32;
	y = _Generic(x, int: 1, long: x >> 32);
	y = __builtin_choose_expr(1, 1, x >> 32);
	y = __builtin_constant_p(x >> 32);
	for (int i = 1 << 32; i; ) ;
	y = (x >> 32, 1);
	y = -(x >> 32);
	y = p ? : x >> 32;
	y = 1 ? : x >> 32;
	return (void)(x << 32);
}
