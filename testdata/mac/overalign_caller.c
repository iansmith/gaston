/* A bit-field of an over-aligned type (overalign.h). This side fills the
 * structures and says how large it has them; the other reads them, by value
 * and as the second of two in an array, and says how large it has them. */
#include "overalign.h"

void putl(long v);

int main(void)
{
	struct stays s[2] = { { 1, 2, 3 }, { 4, 3, 5 } };
	struct moves m[2] = { { 6, 0x1234567, 7 }, { 8, 0x7654321, 9 } };
	struct run r[2] = { { 10, 1, 2, 0x2345678, 11 }, { 12, 3, 2, 0x8765432, 13 } };
	struct after a[2] = { { 0x123456789abcdefLL, 1, 2, 14 }, { 0x23456789abcdef1LL, 3, 1, 15 } };
	struct narrow n[2] = { { { 16, 17, 18 }, 3, 0x2a, 19 }, { { 20, 21, 22 }, 2, 0x15, 23 } };
	struct far f[2] = { { { 24 }, 0x55, 0xaa, 25 }, { { 26 }, 0xaa, 0x55, 27 } };
	struct ownalign o[2] = { { 28, 1, 29 }, { 30, 2, 31 } };
	struct crossing x[2] = { { 34, 0x34567, 35 }, { 36, -0x45678, 37 } };
	union both b[2] = { { 32 }, { 33 } };

	putl(SIZES(struct stays)), putl(stays(s[0], &s[1]));
	putl(SIZES(struct moves)), putl(moves(m[0], &m[1]));
	putl(SIZES(struct run)), putl(run(r[0], &r[1]));
	putl(SIZES(struct after)), putl(after(a[0], &a[1]));
	putl(SIZES(struct narrow)), putl(narrow(n[0], &n[1]));
	putl(SIZES(struct far)), putl(far(f[0], &f[1]));
	putl(SIZES(struct ownalign)), putl(ownalign(o[0], &o[1]));
	putl(SIZES(struct crossing)), putl(crossing(x[0], &x[1])), putl(x[1].x);
	putl(SIZES(union both)), putl(both(b[0], &b[1]));
	return 0;
}
