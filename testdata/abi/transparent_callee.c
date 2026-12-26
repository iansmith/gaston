#include "transparent.h"
#include <stdarg.h>
void putl(long v);

long f_ptr(int n, ptr p, ptr q) { return n * 100 + *p.i * 10 + *q.c; }
long f_num(num a, num b, num c) { return a.l * 10000 + b.i * 100 + c.c; }
long f_wide(int n, wide w, int m) { return n * 1000 + w.p.a * 100 + w.p.b * 10 + m; }
long f_mixed(float a, mixed m, long b, float c) { return (long)(a * 1000 + m.f.x * 100 + m.f.y * 10 + c) + b * 10000; }
long f_cut(int n, cut c, int m) { return n * 10000 + c.s.a[0] * 1000 + c.s.a[1] * 100 + c.s.a[2] * 10 + m; }
long f_ref(int n, ref r, int m) { long v = n * 10000 + r.s.a[0] * 1000 + r.s.a[1] * 100 + r.s.a[2] * 10 + m; r.s.a[0] = -1; return v; }
long f_al(int n, union al u, int m) { return n * 10000 + u.s.c[0] * 1000 + u.s.c[1] * 100 + u.s.c[2] * 10 + m + ((long)&u & 127); }
long f_stack(long a, long b, long c, long d, long e, long f, long g, wide w, num n, ptr p, mixed m, int z)
{
	putl(a + b + c + d + e + f + g);
	putl(w.p.a); putl(w.p.b); putl(n.i); putl(*p.i); putl((long)(m.f.x * 8)); putl((long)(m.f.y * 8));
	return z;
}
long f_fstack(double a, double b, double c, double d, double e, double f, double g, mixed m, mixed k, float z)
{
	putl((long)(a + b + c + d + e + f + g));
	putl((long)(m.f.x * 8)); putl((long)(m.f.y * 8)); putl((long)(k.f.x * 8)); putl((long)(k.f.y * 8));
	return (long)(z * 8);
}
num r_num(num a) { a.l = a.l * 2; return a; }
long f_old(n, p, w) int n; ptr p; wide w; { return n * 1000 + *p.i * 100 + w.p.a * 10 + w.p.b; }
long f_va(int n, ...)
{
	va_list ap; long s = 0; int i;
	va_start(ap, n);
	for (i = 0; i < n; i++) s = s * 100 + *va_arg(ap, int *);
	s = s * 100 + va_arg(ap, int);
	va_end(ap);
	return s;
}
long f_plain(ptr p, long n) { return *p.i * n; }
