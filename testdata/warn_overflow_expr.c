/* -Woverflow for an operation on integer constants whose result does not fit
   its signed type: gcc 13 warns once for the operation that overflows, and
   not for what is computed from its result. Every line here has the warnings
   of gcc 13, or none: see TestOverflowExpressionWarning. */
#include <limits.h>
int x, y; long l; unsigned u; long long ll; short s; char c; double d;
enum { BIG = INT_MAX };
int g1 = INT_MAX + 1;
long g2 = LONG_MAX + 1;
int g3 = 0 ? INT_MAX + 1 : 2;
int g4 = sizeof(INT_MAX + 1);
long g5 = INT_MAX * 2L;
void g(int p);
void operations(int p)
{
	y = INT_MAX + 1;
	y = INT_MAX + 2;
	y = INT_MIN - 1;
	y = -INT_MIN;
	y = INT_MAX * 2;
	y = 65536 * 65536;
	y = 46341 * 46341;
	y = 46340 * 46340;
	y = INT_MIN / -1;
	y = INT_MIN % -1;
	y = INT_MIN * -1;
	y = BIG + 1;
	y = 'a' * INT_MAX;
	y = (INT_MAX + 1) / 2;
	y = INT_MAX + 1 + 1;
	y = INT_MAX + 1 - 1;
	y = 1 + INT_MAX;
	y = -1 + INT_MIN;
	y = INT_MAX - -1;
	y = INT_MAX - INT_MIN;
	l = LONG_MAX + 1;
	l = LONG_MIN - 1;
	l = -LONG_MIN;
	l = LONG_MAX * 2;
	l = 4294967296 * 4294967296;
	l = INT_MAX + 1L;
	l = INT_MAX + 1;
	l = INT_MAX * 2;
	l = 1000000 * 1000000;
	l = 1000000L * 1000000;
	ll = LLONG_MAX + 1;
	ll = LLONG_MAX + 1LL;
	u = UINT_MAX + 1;
	u = UINT_MAX * 2;
	u = 0u - 1;
	u = -1u;
	y = INT_MAX + 1u;
	y = (short)32767 + 1;
	y = (short)(32767 + 1);
	y = (char)127 + 1;
	y = SHRT_MAX * SHRT_MAX;
	y = SHRT_MAX * SHRT_MAX * 3;
	y = INT_MAX << 1;
	y = 1 << 31;
	y = -1 << 1;
	y = INT_MIN >> 1;
	y = ~INT_MAX - 1;
	y = sizeof(INT_MAX + 1);
	y = _Alignof(INT_MAX + 1);
	__typeof__(INT_MAX + 1) t;
	y = 1 ? 2 : INT_MAX + 1;
	y = 0 ? INT_MAX + 1 : 2;
	y = 0 ? 2 : INT_MAX + 1;
	y = p ? 2 : INT_MAX + 1;
	y = 0 && INT_MAX + 1;
	y = 1 || INT_MAX + 1;
	y = 1 && INT_MAX + 1;
	if (0) y = INT_MAX + 1;
	y = p + INT_MAX + 1;
	y = p + (INT_MAX + 1);
	y = INT_MAX + p + 1;
	y = x + 1 + INT_MAX;
	y = (INT_MAX + 1) + p;
	y = p * (INT_MAX * 2);
	y = (long)INT_MAX + 1;
	y = (long)(INT_MAX + 1);
	y = (unsigned)INT_MAX + 1;
	y = INT_MAX + (0, 1);
	y = INT_MAX + (p, 1);
	y = INT_MAX + (int)1.5;
	y = INT_MAX + sizeof(int);
	y = INT_MAX + (int)sizeof(int);
	y = -(-INT_MAX - 1);
	y = - -INT_MAX;
	y = INT_MAX - (-INT_MAX - 1);
	y = 0x7fffffff + 0x7fffffff;
	y = 0x7fffffff + 0x80000000;
	y = 2147483647 + 2147483648;
	y = -2147483648 - 1;
	y = (-2147483647 - 1) - 1;
	d = INT_MAX + 1;
	d = 1e308 * 10;
	d = INT_MAX * 2.0;
	y = __builtin_constant_p(INT_MAX + 1);
	y = INT_MAX + 1 == INT_MIN;
	y = (INT_MAX + 1) < 0;
	s = SHRT_MAX + 1;
	c = CHAR_MAX + 1;
	x += INT_MAX + 1;
	x = x ? INT_MAX + 1 : INT_MAX * 2;
	y = (int)(INT_MAX + 1L);
	y = INT_MAX + 1, 3;
	for (y = INT_MAX + 1; y; ) ;
	switch (p) { case INT_MAX + 1: ; }
	return (void)(INT_MAX + 1);
}
#define ADD(a, b) ((a) + (b))
#define NEXT(a) ((a) + 1)
#define KB 1024
#define GB (KB * KB * KB)
#define TB (GB * KB)
#define SECS_PER_YEAR (60 * 60 * 24 * 365)
#define USECS (SECS_PER_YEAR * 1000000)
#define SAFE_TB (sizeof(long) > 4 ? (long)GB * KB : 0)
int x, y; long l; long long ll; __int128 w; unsigned long ul;
struct s { int m; int a[2]; } v = { INT_MAX + 1, { 0, INT_MIN - 1 } };
int ga[2] = { INT_MAX * 2, 1 ? 0 : INT_MAX * 2 };
static long gl = LONG_MAX + 1L;
void places(int p)
{
	static int s1 = INT_MAX + 1;
	int l1 = INT_MAX + 1;
	int l2[2] = { INT_MAX + 1, p };
	struct s l3 = { INT_MAX + 1 };
	l = TB;
	l = GB;
	l = USECS;
	l = SAFE_TB;
	y = ADD(INT_MAX, 1);
	y = NEXT(INT_MAX);
	y = ADD(INT_MAX, p);
	l = LLONG_MIN - 1;
	l = -LLONG_MIN;
	l = -(LONG_MIN);
	l = -(long long)LONG_MIN;
	l = (long long)LONG_MAX + 1;
	w = ((__int128)1 << 126) * 2;
	w = ((__int128)1 << 126) * 4;
	w = -(__int128)LONG_MIN;
	l = INT_MAX + 1L;
	l = (long)INT_MAX + 1;
	l = INT_MAX + (long)1;
	y = (char)127 + (char)1;
	y = (signed char)-128 - 1;
	y = -(signed char)-128;
	y = -(short)-32768;
	y = 2147483647 + 1;
	y = 0x7fffffff * 0x7fffffff;
	y = 0xffffffff * 2;
	y = 0x7fffffffffffffff + 1;
	y = 0xffffffffffffffff + 1;
	y = 9223372036854775807 + 1;
	y = -9223372036854775807 - 2;
	y = 1073741824 * 2;
	y = 1073741824 * -2;
	y = 1073741824 * -2 - 1;
	y = -1073741824 * 2 - 1;
	y = 3 * 715827883;
	y = 2147483647 / -1;
	y = (-2147483647 - 1) / -1;
	y = (-2147483647 - 1) % -1;
	y = (-2147483647 - 1) / 1;
	l = (-9223372036854775807 - 1) / -1;
	l = (-9223372036854775807L - 1) % -1L;
	y = INT_MAX + 1 ? 1 : 2;
	y = (INT_MAX + 1, 2);
	y = !(INT_MAX + 1);
	y = ~(INT_MAX + 1) + 1;
	y = -(INT_MAX + 1);
	y = +(INT_MAX + 1) - 1;
	y = (1 ? INT_MAX + 1 : 0) - 1;
	y = (0 ? 0 : INT_MAX + 1) - 1;
	y = (int)(INT_MAX + 1) - 1;
	y = (long)(INT_MAX + 1) - 1;
	y = (INT_MAX + 1) * (INT_MAX + 1);
	y = (INT_MAX + 1) + (INT_MIN - 1);
	y = INT_MAX + 1 + INT_MAX + 1;
	y = (INT_MAX - 1 + 1) + 1;
	y = INT_MAX - 1 + 1 + 1;
	y = INT_MAX + (1 - 1) + 1;
	y = p == INT_MAX + 1;
	y = p < INT_MAX * 2;
	y = ga[INT_MAX + 1 < 0];
	y = (&v)->a[INT_MAX * 2 + 3];
	g(INT_MAX + 1);
	if (INT_MAX + 1) ;
	while (INT_MAX + 1 > 0) ;
	do ; while (INT_MAX * 2 == 1);
	for (; INT_MAX + 1 > 0; x = INT_MAX + 1) ;
	y = p ?: INT_MAX + 1;
	y = 1 ?: INT_MAX + 1;
	y = 0 ?: INT_MAX + 1;
	y = __builtin_expect(INT_MAX + 1, 0);
	y = __builtin_choose_expr(1, 1, INT_MAX + 1);
	y = _Generic(1, int: 1, default: INT_MAX + 1);
	y = _Generic(INT_MAX + 1, int: 1);
	y = sizeof(int[INT_MAX / 1000000 + 1]) > 1;
	y = ((void)(INT_MAX + 1), 2);
	ul = INT_MAX * 2UL;
	ul = INT_MAX * 2 * 2UL;
	ul = 2UL * INT_MAX * 2;
	(void)s1; (void)l1; (void)l2; (void)l3;
}
