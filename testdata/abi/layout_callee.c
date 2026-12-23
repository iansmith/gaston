#include "layout.h"

struct nest4 turn(struct nest4 s) { struct nest4 r; r.p.x = s.p.y; r.p.y = s.q; r.q = s.p.x; return r; }
float weigh(struct nest4 s, struct nest4 t, struct nest4 u)
{
	return s.p.x + 2 * s.p.y + 3 * s.q + 4 * t.p.x + 5 * t.p.y + 6 * t.q + 7 * u.p.x + 8 * u.p.y + 9 * u.q;
}
struct nest4 *next4(struct nest4 *p) { return p + 1; }
long sum4(struct nest4 *p, int n)
{
	double r = 0;
	while (n-- > 0) { r = r * 2 + p->p.x + p->p.y * 10 + p->q * 100; p++; }
	return r;
}
struct s12 *skip12(struct s12 *p, long n) { p++; return p + n; }
long sum12(struct s12 *p, struct s12 *end)
{
	long r = 0;
	for (; p < end; p++) r = r * 10 + p->a + p->b + p->c;
	return r * 100 + (end - p);
}
int sum3(struct s3 *p, int n) { int i, r = 0; for (i = 0; i < n; i++) r = r * 10 + p[i].a[0] + (p + i)->a[2]; return r; }
void scale(float *p, int n, float by) { while (n--) *p++ *= by; }
int tally(int *p, int *end) { int r = 0; while (p != end) r = r * 10 + *p++; return r; }
short widest(short *p, int n) { short m = p[0]; int i; for (i = 1; i < n; i++) if (p[i] > m) m = p[i]; return m; }
struct flags flip(struct flags f) { f.on = !f.on; f.level = -f.level; f.rest++; return f; }
_Bool both(_Bool a, _Bool b) { return a + b == 2; }
_Bool nonzero(int v) { return v; }
_Bool *mark(_Bool *p, int v) { *p++ = v; return p; }
signed char low(int v) { return v; }
unsigned char ulow(int v) { return v; }
short half(int v) { return v; }
int neg(int v) { return -v; }
unsigned uneg(int v) { return -v; }
