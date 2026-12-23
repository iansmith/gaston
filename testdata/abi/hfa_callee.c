#include "hfa.h"

struct f1 incf1(struct f1 s) { s.a = s.a + 1; return s; }
struct f2 swapf2(struct f2 s) { struct f2 r; r.a = s.b; r.b = s.a; return r; }
struct f3 rotf3(struct f3 s) { struct f3 r; r.a = s.b; r.b = s.c; r.c = s.a; return r; }
struct f4 revf4(struct f4 s) { struct f4 r; r.a = s.d; r.b = s.c; r.c = s.b; r.d = s.a; return r; }
struct d1 incd1(struct d1 s) { s.a = s.a + 1; return s; }
struct d2 swapd2(struct d2 s) { struct d2 r; r.a = s.b; r.b = s.a; return r; }
struct d3 rotd3(struct d3 s) { struct d3 r; r.a[0] = s.a[1]; r.a[1] = s.a[2]; r.a[2] = s.a[0]; return r; }
struct d4 revd4(struct d4 s) { struct d4 r; r.a = s.d; r.b = s.c; r.c = s.b; r.d = s.a; return r; }
struct d5 revd5(struct d5 s) { struct d5 r; r.a = s.e; r.b = s.d; r.c = s.c; r.d = s.b; r.e = s.a; return r; }
struct nest rotn(struct nest s) { struct nest r; r.p.a = s.p.b; r.p.b = s.q; r.q = s.p.a; return r; }
struct fd negfd(struct fd s) { s.a = -s.a; s.b = -s.b; return s; }
struct fi negfi(struct fi s) { s.a = -s.a; s.b = -s.b; return s; }
union uf swapuf(union uf u) { union uf r; r.b.a = u.b.b; r.b.b = u.a; return r; }

double spillf(double a, float b, double c, struct f4 d, struct f3 e, float f, struct f2 g, double h, struct d2 i, int j)
{
	return a + 2 * b + 3 * c + 4 * d.a + 5 * d.b + 6 * d.c + 7 * d.d + 8 * e.a + 9 * e.b + 10 * e.c
		+ 11 * f + 12 * g.a + 13 * g.b + 14 * h + 15 * i.a + 16 * i.b + 17 * j;
}

double through(double (*fn)(float, struct f3, double, int, struct d4), float x)
{
	struct f3 s;
	struct d4 t;
	s.a = 1.5f; s.b = 2.5f; s.c = 3.5f;
	t.a = 10.0; t.b = 20.0; t.c = 30.0; t.d = 40.0;
	return fn(x, s, 0.25, 7, t);
}
