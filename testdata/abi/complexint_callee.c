#include <stdarg.h>
#include "complexint.h"

ci gci = 15 - 25i;
cs gcs[3] = { 1, 2i, 3 + 4i };
struct sm gsm = { 7 - 1i, -300 + 200i, 100000 - 200000i, 5000000000 + 6000000000i };

cc addc(cc a, cc b) { return a + b; }
csc addsc(csc a, csc b) { return a + b; }
cuc adduc(cuc a, cuc b) { return a + b; }
cs adds(cs a, cs b) { return a + b; }
cus addus(cus a, cus b) { return a + b; }
ci addi(ci a, ci b) { return a + b; }
cu addu(cu a, cu b) { return a + b; }
cl addl(cl a, cl b) { return a + b; }
cul addul(cul a, cul b) { return a + b; }
cll addll(cll a, cll b) { return a + b; }
cw addw(cw a, cw b) { return a + b; }
cuw adduw(cuw a, cuw b) { return a + b; }
ci conji(ci z) { return ~z; }

cl widen(cc a, csc b, cuc c, cs d, cus e)
{
	return a + 10 * (cl)b + 100 * (cl)c + 1000 * (cl)d + 100000 * (cl)e;
}

long parts(cc a, csc b, cuc c, cs d, cus e, ci f, cu g, cl h)
{
	return __real__ a + 2 * __imag__ a + 3 * __real__ b + 4 * __imag__ b + 5 * __real__ c + 6 * __imag__ c
		+ 7 * __real__ d + 8 * __imag__ d + 9 * __real__ e + 10 * __imag__ e + 11L * __real__ f + 12L * __imag__ f
		+ 13L * __real__ g + 14L * __imag__ g + 15 * __real__ h + 16 * __imag__ h;
}

cl spill(cl a, cl b, cl c, int n, cl d, ci e, cc f, long g, cs h)
{
	return a + 2 * b + 3 * c + n + 4 * d + 5 * (cl)e + 6 * (cl)f + 7 * g + 8 * (cl)h;
}

ci nine(ci a, cc b, cs c, ci d, cc e, cs f, ci g, cc h, cc i, cs j, ci k)
{
	return a + 2 * (ci)b + 3 * (ci)c + 4 * d + 5 * (ci)e + 6 * (ci)f + 7 * g + 8 * (ci)h + 9 * (ci)i + 10 * (ci)j + 11 * k;
}

cl mixed(int a, ci z, double x, struct l2 s, cc w, float y, cl q, long b, cw v, long c, cs u, double _Complex f)
{
	cl r = z + 2 * (cl)w + 3 * q + 5 * (cl)u;
	__real__ r += a + (long)x + s.a + (long)y + b + (long)__real__ v + (long)(__real__ v >> 64) + (long)__real__ f;
	__imag__ r += s.b + c + (long)__imag__ v + (long)(__imag__ v >> 64) + (long)__imag__ f;
	return r;
}

struct sc incsc(struct sc s) { s.c += 1; s.z += 1 + 2i; return s; }
struct si incsi(struct si s) { s.z = ~s.z * 2; s.n += 1; return s; }
struct sl incsl(struct sl s) { s.z *= 1i; s.n += 1; return s; }

struct sm incsm(struct sm s)
{
	s.a += 1;
	s.b += 1i;
	s.c = -s.c;
	s.d = s.d + s.c;
	return s;
}

struct sa revsa(struct sa s)
{
	struct sa r;
	r.a[0] = s.a[2];
	r.a[1] = ~s.a[1];
	r.a[2] = s.a[0];
	r.b = s.b + 1;
	return r;
}

union ui negui(union ui u) { u.z = -u.z; return u; }
struct sw incsw(struct sw s) { s.z += ((__int128)1 << 64) + 1 + 2i; return s; }

cl sumarray(const ci *p, int n)
{
	cl s = 0;
	int i;
	for (i = 0; i < n; i = i + 1)
		s += p[i];
	return s;
}

void fill(cs *p, int n)
{
	int i;
	for (i = 0; i < n; i = i + 1)
		p[i] = i * 100 - i * 1i;
}

cl vsumlist(const char *fmt, valist ap)
{
	cl s = 0;
	for (; *fmt; fmt = fmt + 1) {
		switch (*fmt) {
		case 'c': s += va_arg(ap, cc); break;
		case 's': s += va_arg(ap, cs); break;
		case 'i': s += va_arg(ap, ci); break;
		case 'l': s += va_arg(ap, cl); break;
		case 'w': {
			cw w = va_arg(ap, cw);
			s += (long)__real__ w + (long)(__real__ w >> 64) + ((long)__imag__ w + (long)(__imag__ w >> 64)) * 1i;
			break;
		}
		case 'n': s += va_arg(ap, int); break;
		case 'r': s += (long)va_arg(ap, double); break;
		case 'm': {
			struct sm m = va_arg(ap, struct sm);
			s += m.a + (cl)m.b + m.c + m.d;
			break;
		}
		case 't': {
			struct si t = va_arg(ap, struct si);
			s += t.z + t.n;
			break;
		}
		}
	}
	return s;
}

cl vsum(const char *fmt, ...)
{
	va_list ap;
	cl s;
	va_start(ap, fmt);
	s = vsumlist(fmt, ap);
	va_end(ap);
	return s;
}

ci through(ci (*fn)(cc, ci, cl), cc a)
{
	return fn(a, gci, 1000000000000 + 2000000000000i) + 1;
}

static cs subs(cs a, cs b) { return a - b; }

cs (*pick(int which))(cs, cs)
{
	return which ? subs : adds;
}
