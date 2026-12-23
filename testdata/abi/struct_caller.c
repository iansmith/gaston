#include "struct.h"
void putl(long v);

struct l3 gl3;
struct c163 pad[3];

long cbfn(struct l2 s, struct c17 t, int n) { return s.a * 1000 + s.b * 100 + t.a[16] * n; }
struct l3 cbmk(int v) { struct l3 r; r.a = v; r.b = v + 1; r.c = v + 2; return r; }

int main(void)
{
	struct c1 c1; struct c3 c3; struct c7 c7; struct i2 i2; struct i3 i3; struct l2 l2;
	struct mix mix; struct l3 l3; struct c17 c17; struct c163 big; struct al16 al; union ul ul;
	struct cb cb;
	struct c7 near[3];
	struct l2 (*fp)(struct l2);
	int i;
	long sum;

	c1.a = 41; c1 = inc1(c1); putl(c1.a);
	c3.a = 1; c3.b = 2; c3.c = 3; c3 = inc3(c3); putl(c3.a * 10000 + c3.b * 100 + c3.c);
	for (i = 0; i < 7; i++) c7.a[i] = i;
	/* A result of 7 bytes must not touch the neighbouring element. */
	near[0] = c7; near[1] = c7; near[2] = c7;
	near[1] = inc7(near[1]);
	putl(near[0].a[6]); putl(near[1].a[0]); putl(near[1].a[6]); putl(near[2].a[0]);
	i2.a = -1; i2.b = 7; i2 = swapi2(i2); putl(i2.a); putl(i2.b);
	i3.a = 1; i3.b = -2; i3.c = 3; i3 = rot3(i3); putl(i3.a); putl(i3.b); putl(i3.c);
	l2.a = 5000000000; l2.b = -6; l2 = swapl2(l2); putl(l2.a); putl(l2.b);
	fp = swapl2; l2 = fp(l2); putl(l2.a);
	l2 = (*fp)(l2); putl(l2.a);
	mix.a = 0; mix.b = 300; mix.c = -70000; mix.d = 5000000000; mix = negmix(mix);
	putl(mix.a); putl(mix.b); putl(mix.c); putl(mix.d);
	l3.a = 1; l3.b = 2; l3.c = 3; l3 = rotl3(&l3); putl(l3.a * 100 + l3.b * 10 + l3.c);
	gl3 = l3; gl3 = rotl3(&gl3); putl(gl3.a * 100 + gl3.b * 10 + gl3.c);
	c17 = fill17(100); putl(c17.a[0]); putl(c17.a[16]);
	for (i = 0; i < 163; i++) { pad[0].a[i] = 1; pad[2].a[i] = 2; }
	pad[1] = fill163(7);
	sum = 0;
	for (i = 0; i < 163; i++) sum = sum + pad[0].a[i] * 1000000 + pad[1].a[i] + pad[2].a[i] * 1000;
	putl(sum);
	big = pad[1];
	putl(clobber(l3, big)); putl(l3.a); putl(big.a[5]);
	putl(clobber(gl3, pad[1])); putl(gl3.a); putl(pad[1].a[5]);
	ul.l = 1000; ul = addul(ul, 234); putl(ul.l);
	l2.a = 8; l2.b = 9;
	putl(spill(1, 2, 3, 4, 5, 6, 7, l2, 10, c3, 'A'));
	al.a = 6; putl(even(1, al, 2)); putl(evenstack(1, 2, 3, 4, 5, 6, 7, 8, 9, al, 10));
	putl(manyref(l3, l3, l3, l3, l3, l3, l3, l3, l3, 11)); putl(l3.a);
	cb.fn = cbfn; cb.mk = cbmk; putl(usecb(&cb));
	return 0;
}
