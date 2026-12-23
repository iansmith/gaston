#include "wide.h"
void putl(long v);
void putd(double d);

int main(void)
{
	wide w1, w2, w3, w4, w5, w6, w7, w8, w9, r;
	i128 a, b, c, d, q;
	MAKE(w1, 1.5); MAKE(w2, 2.5); MAKE(w3, 3.5); MAKE(w4, 4.5); MAKE(w5, 5.5);
	MAKE(w6, 6.5); MAKE(w7, 7.5); MAKE(w8, 8.5); MAKE(w9, 9.5);
	r = wides(1, w1, 0.25, w2, w3, w4, w5, w6, w7, 2, w8, 0.75, w9);
	putd(VALUE(r));
	a = 11; a = (a << 64) + 12;
	b = 21; b = (b << 64) + 22;
	c = 31; c = (c << 64) + 32;
	d = 41; d = (d << 64) + 42;
	q = quads(1, a, 2, b, 3, c, 4, d);
	putl((long)(q >> 64));
	putl((long)q);
	return 0;
}
