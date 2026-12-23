#include "scalar.h"
void putl(long v);
void putd(double d);

long ints10(int a, int b, int c, int d, int e, int f, int g, int h, int i, int j)
{
	putl(a); putl(b); putl(c); putl(d); putl(e);
	putl(f); putl(g); putl(h); putl(i); putl(j);
	return (long)i * 1000 + j;
}

long widths(signed char a, unsigned char b, short c, u16 d,
            int e, unsigned int f, long g, unsigned long h,
            signed char i, unsigned char j, short k, u16 l,
            int m, unsigned int n, long o, char *p)
{
	putl(a); putl(b); putl(c); putl(d); putl(e); putl(f); putl(g); putl((long)h);
	putl(i); putl(j); putl(k); putl(l); putl(m); putl(n); putl(o); putl(p[1]);
	return -5000000000;
}

double doubles10(double a, double b, double c, double d, double e,
                 double f, double g, double h, double i, double j)
{
	putd(a); putd(b); putd(c); putd(d); putd(e);
	putd(f); putd(g); putd(h); putd(i); putd(j);
	return i * 100.0 + j;
}

float floats10(float a, float b, float c, float d, float e,
               float f, float g, float h, float i, float j)
{
	putd(a); putd(b); putd(c); putd(d); putd(e);
	putd(f); putd(g); putd(h); putd(i); putd(j);
	return i * 100.0f + j;
}

double mixed(int a, double b, long c, float d, int e, int f, int g, int h,
             int i, int j, float k, double l, double m, double n, double o,
             double p, float q, int r, double s, unsigned char t)
{
	putl(a); putd(b); putl(c); putd(d); putl(e); putl(f); putl(g); putl(h);
	putl(i); putl(j); putd(k); putd(l); putd(m); putd(n); putd(o);
	putd(p); putd(q); putl(r); putd(s); putl(t);
	return s;
}

int fcmp(float a, double b, float c)
{
	return (a < b) + 2 * (b < c);
}

float halff(float x) { return x * 0.5f; }
double halfd(double x) { return x * 0.5; }
unsigned long ulong_max(void) { return 0xffffffffffffffff; }
char *second(char *a, char *b) { return b; }

int apply(int (*fn)(int, int, int, int, int, int, int, int, int, int), int base)
{
	return fn(base, base + 1, base + 2, base + 3, base + 4,
	          base + 5, base + 6, base + 7, base + 8, base + 9);
}
