#include "pack.h"
#include <stddef.h>

struct p9 twice9(struct p9 v) { v.d *= 2; v.tag++; return v; }
struct p17 swap17(struct p17 v) { long t = v.a; v.a = v.b; v.b = t; v.tag = -v.tag; return v; }
struct pf turnf(struct pf v) { struct pf r = {v.y, -v.x}; return r; }
struct pbits rebits(struct pbits v) { v.low = -v.low; v.mid += 1000; v.wide <<= 4; v.end ^= v.c; return v; }
struct pnest renest(struct pnest v, struct p9 in) { v.in = in; v.s += v.c; return v; }
struct p2 add2(struct p2 a, struct p2 b) { a.c += b.c; a.i += b.i; a.d += b.d; a.l += b.l; return a; }
struct p4 fill4(char c, double d, int i) { struct p4 r = {c, d, 0, i}; return r; }
union u4 pick4(union u4 u, int which) { union u4 r; if (which) r.d = u.l; else r.l = u.c; return r; }
long walk9(struct p9 *p, int n) { long s = 0; while (n--) { s += p->tag + (long)p->d; p++; } return s; }
double *field9(struct p9 *p) { return &p->d; }
long *field2(struct p2 *p) { return &p[1].l; }
long many(char c, struct p9 a, char d, struct p2 b, struct p17 e, struct pf f, struct p9 g, struct p2 h)
{
	return c + a.tag + (long)a.d + d + b.c + b.i + b.d + b.l + e.tag + e.a + e.b + (long)f.x + (long)f.y
		+ g.tag + (long)g.d + h.c + h.i + h.d + h.l;
}
long sizes(void)
{
	return sizeof(struct p9) + 100 * sizeof(struct p17) + 10000 * sizeof(struct pbits) + 1000000 * sizeof(struct pnest)
		+ 100000000 * (sizeof(struct p2) + _Alignof(struct p2)) + 10000000000 * (sizeof(struct p4) + offsetof(struct p4, i))
		+ 1000000000000 * (sizeof(struct plain) + offsetof(struct plain, b));
}
long globals(void)
{
	long s = g9[0].tag + (long)g9[1].d + g9[2].tag + gbits.low + gbits.mid + (long)gbits.wide + gbits.end
		+ gplain.a.tag + (long)gplain.a.d + gplain.b.i + gplain.b.l + gplain.l;
	g9[1].d = 0.5; gbits.mid = -5; gbits.wide = 1UL << 39; gplain.b.l = -9;
	return s;
}
