/* Structures with the Microsoft layout of bit-fields (msstruct.h). This side
 * fills them and says how large it has them; the other reads them, by value
 * and as the second of two in an array, and says how large it has them. */
#include "msstruct.h"

void putl(long v);

int main(void)
{
	struct ticket t[2] = { { 0x333, 0x44, 0x555555, 6, 7 }, { 0x111, 0x22, 0x333333, 4, 5 } };
	struct mixed m[2] = { { 3, 9, 2, 11 }, { 1, 8, 1, 12 } };
	struct zero z[2] = { { 1, 2 }, { 0, 3 } };
	struct after a[2] = { { 4, 5 }, { 6, 7 } };
	struct unnamed u[2] = { { 8, 9 }, { 10, 11 } };
	struct attr r[2] = { { 3, 13, 0xabc, 0x55 }, { 2, 14, 0xdef, 0x2a } };
	union either e[2] = { { 5 }, { 6 } };
	union bits b[2] = { { 7 }, { 1 } };
	struct packed1 p[2] = { { 15, 3, 16, 0x11 }, { 17, 4, 18, 0x22 } };
	struct plain n[2] = { { 0x333, 0x44, 0x555555, 6, 7 }, { 0x111, 0x22, 0x333333, 4, 5 } };

	putl(SIZES(struct ticket)), putl(ticket(t[0], &t[1]));
	putl(SIZES(struct mixed)), putl(mixed(m[0], &m[1]));
	putl(SIZES(struct zero)), putl(zero(z[0], &z[1]));
	putl(SIZES(struct after)), putl(after(a[0], &a[1]));
	putl(SIZES(struct unnamed)), putl(unnamed(u[0], &u[1]));
	putl(SIZES(struct attr)), putl(attr(r[0], &r[1]));
	putl(SIZES(union either)), putl(either(e[0], &e[1]));
	putl(SIZES(union bits)), putl(bits(b[0], &b[1]));
	putl(SIZES(struct packed1)), putl(packed1(p[0], &p[1]));
	putl(SIZES(struct plain)), putl(plain(n[0], &n[1]));
	return 0;
}
