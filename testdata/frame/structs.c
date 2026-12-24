/* Struct temporaries: several needed at once, one read after a call that makes
   another, nested calls with struct arguments and results of every class of
   the calling convention, and values of ?:, of an assignment and of a
   statement expression. */
#include <stdio.h>
#include <stdarg.h>

struct small { int a, b; };                     /* in one register */
struct pair { long a, b; };                     /* in two */
struct big { long v[5]; int tag; };             /* in memory */
struct fl { double x, y, z; };                  /* in three floating-point registers */
struct arr { int n[6]; char c; };

static struct small sm(int a, int b) { struct small s = { a, b }; return s; }
static struct pair pr(long a, long b) { struct pair p = { a, b }; return p; }
static struct big bg(long base, int tag)
{
	struct big b;
	for (int i = 0; i < 5; i++)
		b.v[i] = base * (i + 1) + tag;
	b.tag = tag;
	return b;
}
static struct fl fv(double x) { struct fl f = { x, x * 2, x * x }; return f; }
static struct arr ar(int k) { struct arr a = { { k, k + 1, k + 2, k * 2, k * 3, -k }, 'a' + k % 26 }; return a; }

static struct pair addp(struct pair x, struct pair y) { return pr(x.a + y.a, x.b ^ y.b); }
static struct big addb(struct big x, struct big y)
{
	struct big r = bg(0, x.tag + y.tag);
	for (int i = 0; i < 5; i++)
		r.v[i] = x.v[i] - y.v[4 - i];
	return r;
}
static long sumb(struct big x) { long s = x.tag; for (int i = 0; i < 5; i++) s = s * 3 + x.v[i]; return s; }
static long all(struct small s, struct pair p, struct big b, struct fl f, struct arr a)
{
	return s.a * 7 + s.b + p.a * 11 + p.b + sumb(b) + (long)(f.x + f.y + f.z) + a.n[3] + a.n[5] + a.c;
}
static struct big pick(int which, struct big x, struct big y, struct big z)
{
	x.v[0]++; y.v[1]++; z.v[2]++;                 /* its own copies */
	return which == 0 ? x : which == 1 ? y : z;
}
static long vsum(int n, ...)
{
	va_list ap;
	long s = 0;
	va_start(ap, n);
	while (n-- > 0) {
		struct big b = va_arg(ap, struct big);
		struct small m = va_arg(ap, struct small);
		s += sumb(addb(b, bg(m.a, m.b))) + va_arg(ap, struct pair).b + (long)va_arg(ap, struct fl).z;
	}
	va_end(ap);
	return s;
}

int main(void)
{
	long r = 0;
	struct big keep = bg(3, 9);

	/* Five temporaries at once, each made by a call after the one before. */
	r += all(sm(1, 2), pr(3, 4), bg(5, 6), fv(1.5), ar(7));
	/* One read after later calls made more. */
	r += bg(11, 1).v[4] + bg(12, 2).v[3] * sumb(bg(13, 3)) - addb(bg(14, 4), bg(15, 5)).v[2];
	r += sumb(addb(addb(bg(1, 1), bg(2, 2)), addb(bg(3, 3), addb(bg(4, 4), bg(5, 5)))));
	r += addp(addp(pr(1, 2), pr(3, 4)), addp(pr(5, 6), addp(pr(7, 8), pr(9, 10)))).b;
	r += sm(r & 7, 3).a + sm(4, r & 15).b * pr(r, 5).a + (long)fv(r & 3).z;
	printf("%ld\n", r);

	for (int i = 0; i < 6; i++) {
		struct big b = pick(i % 3, bg(i, 1), addb(keep, bg(i, 2)), bg(100 + i, 3));
		struct big c;
		r += sumb(b) + sumb(i & 1 ? bg(i, 7) : keep) + ar(i).n[i] + ar(i + 1).c;
		r += sumb(c = addb(b, keep)) - sumb(c) * 2 + (c = bg(i, i)).v[1];
		r += sumb(({ struct big t = addb(b, c); t.v[0] += i; t; })) + ({ struct pair p = pr(i, r); addp(p, p); }).a;
		/* The value of a statement expression is the temporary of its last statement, and outlives it. */
		r += sumb(addb(({ long q = i + 1; bg(q, 1); }), bg(i + 2, 2))) + addp(({ r++; pr(i, r); }), pr(3, i)).b
		   + sumb(addb(({ if (i & 1) r--; addb(bg(i, 3), b); }), addb(({ long q = r & 7; bg(q, 4); }), bg(i * 5, 5))));
		keep = addb(pick(2 - i % 3, keep, b, c), bg(1, 1));
		printf("%d %ld %ld %ld\n", i, r, sumb(keep), keep.v[2]);
	}

	r += vsum(3, bg(1, 2), sm(3, 4), pr(5, 6), fv(2.5), addb(keep, bg(7, 8)), sm(9, 10), addp(pr(11, 12), pr(13, 14)),
	          fv(-1.25), pick(1, keep, bg(15, 16), keep), sm(17, 18), pr(19, 20), fv(8));
	printf("%ld %ld\n", r, sumb(keep));
	return 0;
}
