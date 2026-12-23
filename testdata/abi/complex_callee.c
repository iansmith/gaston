#include <stdarg.h>
#include "complex.h"

cd gcd = 1.5 - 2.5i;
cf gcf[3] = { 1.0f, 2.0fi, 3.0f + 4.0fi };
struct mix gmix = { 7, 0.5f - 0.25fi, -8.0 + 16.0i };

cf addf(cf a, cf b) { return a + b; }
cd addd(cd a, cd b) { return a + b; }

cl swapl(cl a, cl b)
{
	cl r;
	MAKEL(r, IML(a) + REL(b), REL(a) - IML(b));
	return r;
}

cd conjd(cd z) { return ~z; }
cf scalef(float x, cf z) { return x * z; }

cd spill(double a, cd b, cd c, cd d, cd e, double f, cf g, float h)
{
	return a + b + 2 * c + 3 * d + 4 * e + 5 * f + 6 * g + 7 * h;
}

cl spilll(cl a, int n, cl b, cl c, cl d, cl e, cf f)
{
	cl r;
	MAKEL(r, REL(a) + 2 * REL(b) + 3 * REL(c) + 4 * REL(d) + 5 * REL(e) + 6 * __real__ f + n,
	      IML(a) + 2 * IML(b) + 3 * IML(c) + 4 * IML(d) + 5 * IML(e) + 6 * __imag__ f);
	return r;
}

cd mixed(int a, cd z, long b, struct l2 s, cf w, char c, struct d2 t, cl q, long d,
         long e, long f, long g, long h, cd y)
{
	cd r = z + 2 * w + 3 * y;
	__real__ r += a + b + s.a + c + t.a + REL(q) + d + f + h;
	__imag__ r += s.b + t.b + IML(q) + e + g;
	return r;
}

struct cc swapcc(struct cc s)
{
	struct cc r;
	r.a = s.b;
	r.b = ~s.a;
	return r;
}

struct ff rotff(struct ff s)
{
	struct ff r;
	r.a = __builtin_complex(s.c, __real__ s.a);
	r.b = __imag__ s.a;
	r.c = s.b;
	return r;
}

struct c5 negc5(struct c5 s)
{
	s.a = -s.a;
	s.b = s.b + s.c;
	s.c = __imag__ s.a;
	return s;
}

struct mix incmix(struct mix s)
{
	s.c = s.c + 1;
	s.f = s.f + 1.0fi;
	s.d = s.d - 1;
	return s;
}

struct arr revarr(struct arr s)
{
	struct arr r;
	r.a[0] = s.a[1];
	r.a[1] = s.a[0];
	return r;
}

union ud negud(union ud u)
{
	u.a[1] = -u.a[1];
	u.z = u.z + 1;
	return u;
}

struct lc inclc(struct lc s)
{
	MAKEL(s.z, REL(s.z) + 1, IML(s.z) - 1);
	return s;
}

cd sumarray(const cd *p, int n)
{
	cd s = 0;
	int i;
	for (i = 0; i < n; i = i + 1)
		s = s + p[i];
	return s;
}

void fill(cf *p, int n)
{
	int i;
	for (i = 0; i < n; i = i + 1)
		p[i] = __builtin_complex((float)i, (float)-i) + gcf[i % 3];
}

cd vsumlist(const char *fmt, valist ap)
{
	va_list own;
	cd s = 0;

	va_copy(own, ap);
	for (; *fmt; fmt = fmt + 1) {
		if (*fmt == 'f') s = s + va_arg(own, cf);
		if (*fmt == 'd') s = s + va_arg(own, cd);
		if (*fmt == 'l') { cl q = va_arg(own, cl); s = s + __builtin_complex(REL(q), IML(q)); }
		if (*fmt == 'i') s = s + va_arg(own, int);
		if (*fmt == 'r') s = s + va_arg(own, double);
		if (*fmt == 'c') { struct cc c = va_arg(own, struct cc); s = s + c.a - c.b; }
		if (*fmt == 'm') { struct mix m = va_arg(own, struct mix); s = s + m.f + m.d + m.c; }
	}
	va_end(own);
	return s;
}

cd vsum(const char *fmt, ...)
{
	va_list ap;
	cd s;

	va_start(ap, fmt);
	s = vsumlist(fmt, ap);
	va_end(ap);
	return s;
}

cd through(cd (*fn)(cf, cd, cl), cf a)
{
	cl q;
	MAKEL(q, 100.0, -200.0);
	return fn(a + 1.0f, __builtin_complex(10.0, 20.0), q) + 0.5;
}

static cf subf(cf a, cf b) { return a - b; }

cf (*pick(int which))(cf, cf)
{
	return which ? subf : addf;
}
