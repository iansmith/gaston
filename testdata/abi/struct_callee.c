#include "struct.h"

struct c1 inc1(struct c1 s) { s.a = s.a + 1; return s; }
struct c3 inc3(struct c3 s) { s.a = s.a + 1; s.b = s.b + 2; s.c = s.c + 3; return s; }
struct c7 inc7(struct c7 s) { s.a[0] = s.a[0] + 1; s.a[6] = s.a[6] + 7; return s; }
struct i2 swapi2(struct i2 s) { struct i2 r; r.a = s.b; r.b = s.a; return r; }
struct i3 rot3(struct i3 s) { struct i3 r; r.a = s.b; r.b = s.c; r.c = s.a; return r; }
struct l2 swapl2(struct l2 s) { struct l2 r; r.a = s.b; r.b = s.a; return r; }
struct mix negmix(struct mix s) { s.a = 1 - s.a; s.b = -s.b; s.c = -s.c; s.d = -s.d; return s; }

/* The result may be assigned to *p: it must not be written before p is read. */
struct l3 rotl3(struct l3 *p)
{
	struct l3 r;
	r.a = p->b; r.b = p->c; r.c = p->a;
	return r;
}

struct c17 fill17(int v) { struct c17 r; int i; for (i = 0; i < 17; i++) r.a[i] = v + i; return r; }
struct c163 fill163(int v) { struct c163 r; int i; for (i = 0; i < 163; i++) r.a[i] = (v + i) % 100; return r; }
union ul addul(union ul u, long n) { u.l = u.l + n; return u; }

long clobber(struct l3 s, struct c163 t)
{
	long r;
	int i;
	r = s.a + s.b + s.c;
	for (i = 0; i < 163; i++) r = r + t.a[i];
	s.a = 0; s.b = 0; s.c = 0;
	for (i = 0; i < 163; i++) t.a[i] = 0;
	return r + s.a + t.a[5];
}

long spill(int a, int b, int c, int d, int e, int f, int g, struct l2 s, int h, struct c3 t, char u)
{
	return a + 2 * b + 3 * c + 4 * d + 5 * e + 6 * f + 7 * g + 1000 * s.a + 100000 * s.b
		+ 8 * h + 9 * t.a + 10 * t.b + 11 * t.c + 12 * u;
}

long even(int a, struct al16 s, int b) { return a + 10 * s.a + 100 * b; }
long evenstack(int a, int b, int c, int d, int e, int f, int g, int h, int i, struct al16 s, int j)
{
	return a + b + c + d + e + f + g + h + 10 * i + 100 * s.a + 1000 * j;
}

long manyref(struct l3 a, struct l3 b, struct l3 c, struct l3 d, struct l3 e,
             struct l3 f, struct l3 g, struct l3 h, struct l3 i, int j)
{
	h.a = 0;
	return a.a + 2 * b.b + 3 * c.c + 4 * d.a + 5 * e.b + 6 * f.c + 7 * g.a + 8 * h.b + 9 * i.c + 10 * j;
}

long usecb(struct cb *p)
{
	struct l2 s;
	struct l3 m;
	s.a = 3; s.b = 4;
	m = p->mk(50);
	return p->fn(s, fill17(10), 5) + m.a + m.b + m.c;
}
