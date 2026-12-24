/* The warnings of constant expressions that the parser folds: enumerators,
   bit-field widths, _Static_assert, constant array bounds, designators,
   alignments. Every line here has the warnings of gcc 13, or none, and none
   in the operands of sizeof, _Alignof and typeof but that for the sizeof of
   an array parameter: see TestParseTimeWarnings. */
#include <limits.h>
int x, y;
enum e1 { A1 = INT_MAX + 1 };
enum e2 { A2 = 1 << 31 };
enum e3 { A3 = (unsigned char)300 };
enum e4 { A4 = 0 ? 1 / 0 : 2 };
enum e5 { A5 = 1 ? 2 : INT_MAX + 1 };
enum e6 { A6 = sizeof(INT_MAX + 1) };
enum e7 { A7 = INT_MAX * 2 / 2 };
enum e8 { A8 = -INT_MIN };
enum e9 { A9 = 1 || 1 / 0 };
enum e10 { A10 = 0 && 1 / 0 };
enum e11 { A11 = (short)70000 };
enum e12 { A12 = 2147483647 + 1 - 1 };
struct s1 { int m : INT_MAX - INT_MAX + 3 + (0 ? INT_MAX + 1 : 0); };
struct s2 { int m : (INT_MAX + 1 ? 3 : 4); };
struct s3 { int m : 1 + (INT_MAX + 1 < 0); };
_Static_assert(INT_MAX + 1 < 0, "wraps");
_Static_assert((INT_MAX + 1) != 0, "wraps");
_Static_assert(1 || 1 / 0, "dead");
_Static_assert(LONG_MAX + 1 < 0, "wraps");
int a2[1 + (0 ? INT_MAX + 1 : 0)];
int a3[sizeof(INT_MAX + 1)];
void p1(int a[(INT_MAX + 1 < 0) + 1]);
void p2(int a[4], char b[sizeof(a)]);
void p3(int a[4], char b[sizeof(a)]) { }
int d1[4] = { [(INT_MAX + 1 < 0)] = 1 };
int d2[4] = { [0 ... (INT_MAX + 1 < 0)] = 1 };
struct s5 { int a[4]; } d3 = { .a[(INT_MAX + 1 < 0)] = 1 };
int al2 __attribute__((aligned((INT_MAX + 1 < 0) ? 8 : 16)));
void f1(void)
{
	enum { L1 = INT_MAX + 1 };
	enum { L2 = (INT_MIN - 1) / 2 };
	struct { int m : (INT_MAX + 1 < 0) + 1; } v1;
	_Static_assert(INT_MAX + 1 < 0, "wraps");
	int b1[(INT_MAX + 1 < 0) + 1];
	y = sizeof(int[(INT_MAX + 1 < 0) + 1]);
	y = sizeof(int[x + (INT_MAX + 1 < 0) + 1]);
	y = _Alignof(int[(INT_MAX + 1 < 0) + 1]);
	int (*q)[(INT_MAX + 1 < 0) + 1] = 0;
	y = (int (*)[(INT_MAX + 1 < 0) + 1])0 == q;
	__typeof__(int[(INT_MAX + 1 < 0) + 1]) b4;
	int b5[4] = { [(INT_MAX + 1 < 0)] = 1 };
	y = ((struct s5){ .a[(INT_MAX + 1 < 0)] = 1 }).a[1];
	(void)v1; (void)b1; (void)b4; (void)b5;
}
void f2(char a[])
{
	enum { M1 = sizeof(a) };
	struct { int m : sizeof(a); } v2;
	_Static_assert(sizeof(a) == 8, "pointer");
	char c1[sizeof(a)];
	static char c3[sizeof(a)];
	y = sizeof(char[sizeof(a)]);
	int c4[16] = { [sizeof(a)] = 1 };
	(void)v2; (void)c1; (void)c3; (void)c4;
}
enum g1 { G1 = 1 << 2, G2 = 1 >> 2, G3 = 300 * 300 * 300 * 30 };
enum g2 { G4 = 65536 * 65536 };
unsigned char uc[(unsigned char)300 + 1];
