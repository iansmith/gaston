/* Reading and writing the members of structures laid out under #pragma pack:
   objects that are static, automatic and in arrays, by value and by pointer,
   scalars of every size at odd addresses, bit-fields, and nested structures. */
#include <stdio.h>
#include <string.h>
#include <stddef.h>

#pragma pack(push, 1)
struct inner { char tag; long v; double d; };
struct one {
	char c;
	short s;
	int i;
	long l;
	float f;
	double d;
	void *p;
	unsigned b1 : 3;
	unsigned b2 : 13;
	long long b3 : 37;
	struct inner in[2];
	__int128 w;
};
#pragma pack(2)
struct two { char c; long l; char e; int i; double d; };
#pragma pack(pop)
struct plain { char c; long l; };

#pragma pack(4)
struct four { char c; double d; long l; char e; };
#pragma pack()

static struct one g1 = { 'a', -2, 3, -4, 5.5f, 6.25, &g1, 5, 4321, -77777777777LL,
	{ { 'x', 10, 1.5 }, { 'y', -11, -2.5 } }, 12 };
struct two g2[3] = { { 'a', 1, 'b', 2, 3 }, { 'c', 4, 'd', 5, 6 }, { 'e', 7, 'f', 8, 9 } };
struct four g4 = { 'q', 0.125, 1L << 40, 'r' };

static void show1(const char *what, const struct one *o, const struct one *self)
{
	printf("%s: %c %d %d %ld %g %g %d %u %u %lld", what, o->c, o->s, o->i, o->l,
	       (double)o->f, o->d, o->p == (void *)self, o->b1, o->b2, (long long)o->b3);
	for (int k = 0; k < 2; k++)
		printf(" [%c %ld %g]", o->in[k].tag, o->in[k].v, o->in[k].d);
	printf(" %ld\n", (long)o->w);
}

static struct two twice(struct two t)
{
	t.l *= 2; t.i *= 2; t.d *= 2; t.c++; t.e++;
	return t;
}

static long sum(struct two *t, int n)
{
	long s = 0;
	for (int k = 0; k < n; k++)
		s += t[k].l + t[k].i + (long)t[k].d + t[k].c + t[k].e;
	return s;
}

int main(void)
{
	printf("%d %d %d %d %d\n", (int)sizeof(struct one), (int)sizeof(struct two), (int)sizeof(struct plain),
	       (int)sizeof(struct four), (int)offsetof(struct one, w));
	show1("static", &g1, &g1);

	struct one a = g1;
	a.p = &a;
	show1("copy", &a, &a);
	a.c = 'z'; a.s = 1234; a.i = -56789; a.l = 1L << 50; a.f = -0.5f; a.d = 1e100;
	a.b1 = 7; a.b2 = 8191; a.b3 = (1LL << 36) - 1;
	a.in[1].v += a.in[0].v; a.in[0].d = a.in[1].d * 4; a.in[0].tag++;
	a.w = (__int128)a.l * 3;
	show1("written", &a, &a);
	a.b1++; a.b2 += 2; a.b3++;
	a.s++; a.i--; a.l >>= 3; a.d /= 1e98; a.w -= 1;
	show1("updated", &a, &a);

	long *lp = &a.in[1].v;          /* an address that is not a multiple of 8 */
	double *dp = &a.d;
	long lv; double dv;
	memcpy(&lv, lp, sizeof lv);
	memcpy(&dv, dp, sizeof dv);
	printf("through pointers: %ld %g %d %d\n", lv, dv, (int)((size_t)lp - (size_t)&a), (int)((size_t)dp - (size_t)&a));

	struct two t = twice(g2[1]);
	printf("two: %c %ld %c %d %g, sum %ld\n", t.c, t.l, t.e, t.i, t.d, sum(g2, 3));
	g2[2] = t;
	g2[0].l = g2[2].l + g2[1].i;
	printf("two: %ld %d %g, sum %ld\n", g2[0].l, g2[2].i, g2[2].d, sum(g2, 3));

	struct four f = g4, *fp = &f;
	fp->d += fp->l; fp->l ^= fp->e; fp->c = fp->e;
	printf("four: %c %g %ld %c %d\n", f.c, f.d, f.l, f.e, (int)offsetof(struct four, l));

	struct plain pl = { 'p', 99 };
	printf("plain: %c %ld %d\n", pl.c, pl.l, (int)offsetof(struct plain, l));
	return 0;
}
