/* An unnamed bit-field in a structure (nameless.h). This side fills the
 * structures and says how large it has them; the other reads them, by value
 * and as the second of two in an array, and says how large it has them. */
#include "nameless.h"

void putl(long v);

int main(void)
{
	struct zero z[2] = { { 1, 2 }, { 3, 4 } };
	struct gap g[2] = { { 5, 6 }, { 7, 8 } };
	struct wide w[2] = { { 9, 10 }, { 11, 12 } };
	struct two t[2] = { { 13, 14, 15 }, { 16, 17, 18 } };
	struct inside i[2] = { { 19, { 20 }, 21 }, { 22, { 23 }, 24 } };
	struct packed p[2] = { { 25, 26, 27, 9, 10 }, { 28, 29, 30, 11, 12 } };
	struct own o[2] = { { 31, 32 }, { 33, 34 } };
	struct ownbits b[2] = { { 35, 36 }, { 37, 38 } };
	union either e[2] = { { 39 }, { 40 } };
	struct limited l[2] = { { 41, 42 }, { 43, 44 } };
	struct named n[2] = { { 45, 3, 46 }, { 47, 2, 48 } };

	putl(SIZES(struct zero)), putl(zero(z[0], &z[1]));
	putl(SIZES(struct gap)), putl(gap(g[0], &g[1]));
	putl(SIZES(struct wide)), putl(wide(w[0], &w[1]));
	putl(SIZES(struct two)), putl(two(t[0], &t[1]));
	putl(SIZES(struct last)), putl(SIZES(struct inside)), putl(inside(i[0], &i[1]));
	putl(SIZES(struct packed)), putl(packed(p[0], &p[1]));
	putl(SIZES(struct own)), putl(own(o[0], &o[1]));
	putl(SIZES(struct ownbits)), putl(ownbits(b[0], &b[1]));
	putl(SIZES(union either)), putl(either(e[0], &e[1]));
	putl(SIZES(struct limited)), putl(limited(l[0], &l[1]));
	putl(SIZES(struct named)), putl(named(n[0], &n[1]));
	return 0;
}
