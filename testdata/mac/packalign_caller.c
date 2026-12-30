/* A bit-field with its own alignment under #pragma pack (packalign.h). This
 * side fills the structures and says how large it has them; the other reads
 * them, by value and as the second of two in an array, and says how large it
 * has them. */
#include "packalign.h"

void putl(long v);

int main(void)
{
	struct beyond b[2] = { { 1, 2, 3, 4 }, { 5, 3, 1, 6 } };
	struct within w[2] = { { 7, 1, 2, 8 }, { 9, 2, 3, 10 } };
	struct mixed m[2] = { { 0x123, 0x15, 0x123456789abcdefLL, 5, 1, 11 }, { 0x321, 0x0a, 0x23456789abcdef1LL, 3, 0, 12 } };
	struct nameless n[2] = { { 13, 1, 14 }, { 15, 2, 16 } };
	struct both t[2] = { { 17, 3, 1, 18 }, { 19, 1, 2, 20 } };
	struct beyond2 b2[2] = { { 21, 1, 2, 22 }, { 23, 0, 3, 24 } };
	struct within2 w2[2] = { { 25, 1, 3, 26 }, { 27, 1, 1, 28 } };
	struct beyond4 b4[2] = { { 29, 2, 1, 30 }, { 31, 3, 2, 32 } };
	struct within4 w4[2] = { { 33, 1, 3, 34 }, { 35, 2, 2, 36 } };
	struct alone a[2] = { { 37, 3, 2, 38 }, { 39, 1, 1, 40 } };

	putl(SIZES(struct beyond)), putl(beyond(b[0], &b[1]));
	putl(SIZES(struct within)), putl(within(w[0], &w[1]));
	putl(SIZES(struct mixed)), putl(mixed(m[0], &m[1]));
	putl(SIZES(struct nameless)), putl(nameless(n[0], &n[1]));
	putl(SIZES(struct both)), putl(both(t[0], &t[1]));
	putl(SIZES(struct beyond2)), putl(beyond2(b2[0], &b2[1]));
	putl(SIZES(struct within2)), putl(within2(w2[0], &w2[1]));
	putl(SIZES(struct beyond4)), putl(beyond4(b4[0], &b4[1]));
	putl(SIZES(struct within4)), putl(within4(w4[0], &w4[1]));
	putl(SIZES(struct alone)), putl(alone(a[0], &a[1]));
	return 0;
}
