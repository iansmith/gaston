#include "wide.h"
void putl(long v);
void putd(double d);

wide wides(int a, wide b, double c, wide d, wide e, wide f, wide g, wide h, wide i,
           int j, wide k, double l, wide m)
{
	putl(a); putd(VALUE(b)); putd(c); putd(VALUE(d)); putd(VALUE(e)); putd(VALUE(f));
	putd(VALUE(g)); putd(VALUE(h)); putd(VALUE(i)); putl(j); putd(VALUE(k)); putd(l);
	putd(VALUE(m));
	return m;
}

void put128(i128 v)
{
	putl((long)(v >> 64));
	putl((long)v);
}

i128 quads(int a, i128 b, int c, i128 d, int e, i128 f, int g, i128 h)
{
	putl(a); put128(b); putl(c); put128(d); putl(e); put128(f); putl(g); put128(h);
	return h;
}
