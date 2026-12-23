#include "hfa.h"
void putl(long v);
void putd(double d);

double cb(float x, struct f3 s, double y, int n, struct d4 t)
{
	return x + 2 * s.a + 3 * s.b + 4 * s.c + 5 * y + 6 * n + t.a + 2 * t.b + 3 * t.c + 4 * t.d;
}

struct d4 gd4;

int main(void)
{
	struct f1 f1; struct f2 f2; struct f3 f3; struct f4 f4;
	struct d1 d1; struct d2 d2; struct d3 d3; struct d4 d4; struct d5 d5;
	struct nest n; struct fd fd; struct fi fi; union uf u;
	struct f3 (*fp)(struct f3);

	f1.a = 1.5f; f1 = incf1(f1); putd(f1.a);
	f2.a = 1.25f; f2.b = -2.5f; f2 = swapf2(f2); putd(f2.a); putd(f2.b);
	f3.a = 1.5f; f3.b = 2.5f; f3.c = 3.5f; f3 = rotf3(f3); putd(f3.a); putd(f3.b); putd(f3.c);
	fp = rotf3; f3 = fp(f3); putd(f3.a); putd(f3.b); putd(f3.c);
	f4.a = 1; f4.b = 2; f4.c = 3; f4.d = 4; f4 = revf4(f4); putd(f4.a); putd(f4.b); putd(f4.c); putd(f4.d);
	d1.a = 7.5; d1 = incd1(d1); putd(d1.a);
	d2.a = 1.125; d2.b = 9; d2 = swapd2(d2); putd(d2.a); putd(d2.b);
	d3.a[0] = 1; d3.a[1] = 2; d3.a[2] = 3; d3 = rotd3(d3); putd(d3.a[0]); putd(d3.a[1]); putd(d3.a[2]);
	d4.a = 1; d4.b = 2; d4.c = 3; d4.d = 4; gd4 = d4; gd4 = revd4(gd4);
	putd(gd4.a); putd(gd4.b); putd(gd4.c); putd(gd4.d);
	d5.a = 1; d5.b = 2; d5.c = 3; d5.d = 4; d5.e = 5; d5 = revd5(d5); putd(d5.a); putd(d5.b); putd(d5.e);
	n.p.a = 1; n.p.b = 2; n.q = 3; n = rotn(n); putd(n.p.a); putd(n.p.b); putd(n.q);
	fd.a = 1.5f; fd.b = 2.5; fd = negfd(fd); putd(fd.a); putd(fd.b);
	fi.a = 1.5f; fi.b = 25; fi = negfi(fi); putd(fi.a); putl(fi.b);
	u.b.a = 1.5f; u.b.b = 4.5f; u = swapuf(u); putd(u.a); putd(u.b.b);
	putd(spillf(1.5, 2.5f, 3.5, f4, f3, 4.5f, f2, 5.5, d2, 3));
	putd(through(cb, 0.5f));
	return 0;
}
