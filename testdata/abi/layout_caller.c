#include "layout.h"
void putl(long v);
void putd(double d);

struct nest4 gn[4] = {{{1, 2}, 3}, {{4, 5}, 6}, {{7, 8}, 9}, {{10, 11}, 12}};
struct s12 gs[5];

int main(void)
{
	struct nest4 arr[3], *p = arr, one;
	struct s12 *q;
	struct s3 t[3] = {{{1, 9, 2}}, {{3, 9, 4}}, {{5, 9, 6}}};
	float f[4] = {1, 2, 3, 4};
	int v[4] = {1, 2, 3, 4}, i;
	short sh[3] = {-5, 300, -7};
	struct flags fl = {1, -7, 41};
	_Bool m[4] = {1, 1, 1, 1}, *mp = m;

	arr[0] = turn(gn[0]); putd(arr[0].p.x); putd(arr[0].p.y); putd(arr[0].q);
	*(arr + 1) = turn(gn[1]); arr[2] = turn(arr[1]);
	putd(p->q); p++; putd(p->q); putd(p->p.x); p += 1; putd(p->q);
	putd(weigh(gn[0], *(gn + 1), arr[2]));
	putl((char *)next4(arr) - (char *)arr); putl(next4(gn) == gn + 1); putd(next4(gn)->q);
	putl(sum4(gn, 4)); putl(sum4(gn + 1, 2));
	one = *next4(gn + 1); putd(one.p.y);

	for (i = 0, q = gs; q < gs + 5; q++, i++) { q->a = i; q->b = 1; q->c = -1; }
	putl(skip12(gs, 2)->a); putl(skip12(gs, 1) - gs); putl(sum12(gs, gs + 5));
	putl((char *)(gs + 1) - (char *)gs);
	putl(sum3(t, 3));
	scale(f + 1, 2, 2.5f); putd(f[0]); putd(f[1]); putd(f[2]); putd(f[3]);
	putl(tally(v, v + 4)); putl(tally(v + 1, &v[3])); putl(widest(sh, 3));

	fl = flip(fl); putl(fl.on); putl(fl.level); putl(fl.rest); fl = flip(fl); putl(fl.on);
	putl(both(1, 1)); putl(both(256, 2)); putl(both(0, 1)); putl(nonzero(256)); putl(nonzero(0));
	mp = mark(mark(mp + 1, 0), 512); putl(mp - m); putl(m[0]); putl(m[1]); putl(m[2]); putl(m[3]);
	putl(low(130)); putl(low(-300)); putl(ulow(-1)); putl(half(40000)); putl(neg(5)); putl(neg(-7)); putl(uneg(1));
	putl(neg(1) < 0); putl(low(255) == -1);
	return 0;
}
