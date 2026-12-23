#include "knr.h"

/* Without a prototype: every argument arrives promoted. */
long ints(c, sc, uc, s, us, i, l) char c; signed char sc; unsigned char uc; short s;
	unsigned short us; int i; long l;
{
	putl(c); putl(sc); putl(uc); putl(s); putl(us); putl(i); putl(l);
	return c + sc + uc + s + us + i + l;
}

double floats(f, d, g) float f; double d; float g;
{
	putd(f); putd(d); putd(g);
	putl(sizeof f);
	return f + d + g;
}

/* More arguments than registers: the rest is on the stack. */
double many(a, b, c, d, e, f, g, h, i, j, k) float a, b, c, d, e, f, g, h, i, j, k;
{
	putd(i); putd(j); putd(k);
	return a + b + c + d + e + f + g + h + i + j + k;
}

long manyi(a, b, c, d, e, f, g, h, i, j, k) char a, b, c, d, e, f, g, h, i; short j; char k;
{
	putl(i); putl(j); putl(k);
	return a + b + c + d + e + f + g + h + i + j + k;
}

long mix(p, f, s, c, q) struct pair p; float f; char *s; char c; struct pair *q;
{
	putl(p.a); putl(p.b); putd(f); putl(s[0]); putl(c); putl(q->b);
	return p.a + c;
}

long dflt(a, b) { return a - b; }

/* The prototype of knr_caller.c is in scope here too: float stays float. */
float proto_float(float, char);
float proto_float(f, c) float f; char c; { putd(f); putl(c); return f * c; }

/* Here it has the promoted types. */
long proto_wide(int, double);
long proto_wide(c, f) char c; float f; { putl(c); putd(f); return c; }
