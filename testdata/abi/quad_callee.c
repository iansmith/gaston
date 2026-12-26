#include "quad.h"
void putl(long v);

void putq(ld x)
{
	union ql u;
	u.q = x;
	putl(u.w[1]);
	putl(u.w[0]);
}

ld gq[3] = { 1.1L, -2.2L, 1.18973149535723176508575932662800702e+4932L };
struct cq gcq = { 'g', 0x1p-16494L, 77 };

ld narrow(int a, ld b, float c, ld d, ld e, ld f, ld g, ld h, ld i, int j, ld k, char l, ld m)
{
	putl(a); putq(b); putq(c); putq(d); putq(e); putq(f); putq(g); putq(h); putq(i);
	putl(j); putq(k); putl(l); putq(m);
	return a + b * c - d / e + f * g - h * i + j - k * l + m;
}
struct q1 one(struct q1 s) { s.a = -s.a; return s; }
struct q2 two(ld a, struct q2 s, double b) { struct q2 r = { s.b * a, s.a + b }; return r; }
struct q4 four(struct q2 a, struct q2 b, struct q4 s, ld x)
{
	/* a and b take v0 to v3, s v4 to v7, x the stack. */
	struct q4 r = { { a.a + s.a[3], a.b + s.a[2], b.a * s.a[1], b.b * s.a[0] + x } };
	return r;
}
struct q5 five(struct q5 s, ld x) { s.a[0] = s.a[4]; s.a[4] = x; return s; }
struct cq mixedq(int n, struct cq s, struct qd t, int m, ld x)
{
	s.c += n;
	s.q = s.q * t.q + t.d;
	s.i += m;
	putq(x);
	return s;
}
struct qc three(struct qc s, cl z) { s.z = s.z * z; s.q = __real__ z; return s; }
union qu unionq(union qu u, ld x) { u.two.b += u.q * x; return u; }
union ql unionl(int a, union ql u, ld x) { putq(u.q); u.q = u.q + a * x; return u; }
cl complexq(cl a, ld b, cl c) { return a / c + b; }
static ld add(ld a, ld b) { return a + b; }
static ld sub(ld a, ld b) { return a - b; }
ld (*pickq(int n))(ld, ld) { return n ? sub : add; }

void showqs(const char *fmt, valist ap)
{
	for (; *fmt; fmt++) {
		if (*fmt == 'q') putq(__builtin_va_arg(ap, ld));
		if (*fmt == 'z') { cl z = __builtin_va_arg(ap, cl); putq(__real__ z); putq(__imag__ z); }
		if (*fmt == '2') { struct q2 s = __builtin_va_arg(ap, struct q2); putq(s.a); putq(s.b); }
		if (*fmt == '4') { struct q4 s = __builtin_va_arg(ap, struct q4); putq(s.a[0]); putq(s.a[3]); }
		if (*fmt == '5') { struct q5 s = __builtin_va_arg(ap, struct q5); putq(s.a[0]); putq(s.a[4]); }
		if (*fmt == 'm') { struct cq s = __builtin_va_arg(ap, struct cq); putl(s.c); putq(s.q); putl(s.i); }
		if (*fmt == 'u') putq(__builtin_va_arg(ap, union ql).q);
		if (*fmt == 'i') putl(__builtin_va_arg(ap, int));
		if (*fmt == 'd') putq(__builtin_va_arg(ap, double));
	}
}
void showq(const char *fmt, ...)
{
	valist ap;
	__builtin_va_start(ap, fmt);
	showqs(fmt, ap);
	__builtin_va_end(ap);
}
