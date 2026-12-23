#include "complex.h"
void putl(long v);
void putd(double d);

#define PD(z) (putd(__real__(z)), putd(__imag__(z)))
#define PL(z) (putd(REL(z)), putd(IML(z)))

static cd cb(cf a, cd b, cl c)
{
	return a + b + __builtin_complex(REL(c), IML(c));
}

int main(void)
{
	cf f = 1.5f - 2.5fi, g = 0.25f + 8.0fi;
	cd z = 3.5 + 4.5i, w = -1.25 + 0.5i;
	cl p, q, r;
	struct l2 l2;
	struct d2 d2;
	struct cc cc;
	struct ff ff;
	struct c5 c5;
	struct mix mix;
	struct arr arr;
	union ud ud;
	struct lc lc;
	cd a[4];
	cf b[5];
	cd (*fp)(cd, cd) = addd;
	int i;

	MAKEL(p, 1.0, 2.0);
	MAKEL(q, 30.0, 40.0);
	PD(addf(f, g)); PD(addd(z, w)); PD(fp(w, w)); PD(conjd(z)); PD(scalef(2.0f, f));
	r = swapl(p, q); PL(r);
	PD(addd(addf(f, g), conjd(addd(z, 1.0))));
	PD(spill(1.0, z, w, z + w, __builtin_complex(100.0, 200.0), 1000.0, f, 2.0f));
	r = spilll(p, 7, q, p, q, r, g); PL(r);
	l2.a = 11; l2.b = 13;
	d2.a = 0.5; d2.b = 0.25;
	PD(mixed(1, z, 2, l2, f, 3, d2, q, 4, 5, 6, 7, 8, w));

	cc.a = z; cc.b = w; cc = swapcc(cc); PD(cc.a); PD(cc.b);
	ff.a = f; ff.b = 10.0f; ff.c = 20.0f; ff = rotff(ff); PD(ff.a); putd(ff.b); putd(ff.c);
	c5.a = z; c5.b = w; c5.c = 9.0; c5 = negc5(c5); PD(c5.a); PD(c5.b); putd(c5.c);
	mix.c = 5; mix.f = g; mix.d = z; mix = incmix(mix); putl(mix.c); PD(mix.f); PD(mix.d);
	mix = incmix(gmix); putl(mix.c); PD(mix.f); PD(mix.d);
	arr.a[0] = f; arr.a[1] = g; arr = revarr(arr); PD(arr.a[0]); PD(arr.a[1]);
	ud.z = z; ud = negud(ud); PD(ud.z); putd(ud.a[0]); putd(ud.a[1]);
	lc.z = q; lc = inclc(lc); PL(lc.z);

	a[0] = z; a[1] = w; a[2] = gcd; a[3] = 1.0i;
	PD(sumarray(a, 4));
	fill(b, 5);
	for (i = 0; i < 5; i = i + 1)
		PD(b[i]);
	PD(gcd); PD(gcf[1]); PD(gcf[2]);

	PD(vsum(""));
	PD(vsum("d", z));
	PD(vsum("f", f));
	PD(vsum("l", q));
	PD(vsum("fdlir", f, z, q, 3, 0.5));
	/* More than eight floating registers: the rest is on the stack. */
	PD(vsum("dddfdfdl", z, w, z, f, w, g, z, p));
	PD(vsum("rfrfrfrfrf", 1.0, f, 2.0, g, 3.0, f, 4.0, g, 5.0, f));
	PD(vsum("iiiiiiiidf", 1, 2, 3, 4, 5, 6, 7, 8, z, f));
	PD(vsum("cmcd", cc, gmix, cc, w));
	PD(vsum("llll", p, q, p, q));
	PD(vsum("rllllf", 0.5, p, q, p, q, g));

	PD(through(cb, f));
	PD(pick(0)(f, g)); PD(pick(1)(f, g));
	return 0;
}
