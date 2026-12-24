#include "complexint.h"
void putl(long v);

#define P(z) (putl(__real__(z)), putl(__imag__(z)))
#define PW(z) (putl(__real__(z)), putl(__real__(z) >> 64), putl(__imag__(z)), putl(__imag__(z) >> 64))

static ci cb(cc a, ci b, cl c)
{
	return a + b + (ci)(c / 1000000);
}

int main(void)
{
	cc c = 100 + 50i, c2 = 3 - 7i;
	csc sc = -100 + 50i, sc2 = -30 + 90i;
	cuc uc = 200 + 250i, uc2 = 100 + 10i;
	cs s = 30000 - 20000i, s2 = 5000 + 123i;
	cus us = 60000 + 1i, us2 = 10000 + 65535i;
	ci i = 2000000000 - 5i, i2 = 147483647 + 2000000000i;
	cu u = 4000000000u + 7i, u2 = 300000000 + 1i;
	cl l = 5000000000 - 6000000000i, l2 = 1 + 0x7fffffffffffffffi;
	cul ul = 0xfffffffffffffff0 + 1i, ul2 = 0x20 + 5i;
	cll ll = -1 - 2i, ll2 = 10 + 20i;
	cw w, w2, w3;
	cuw uw, uw2;
	struct l2 st2;
	struct sc ssc;
	struct si ssi;
	struct sl ssl;
	struct sm ssm;
	struct sa ssa;
	union ui uni;
	struct sw ssw;
	ci a[4];
	cs b[5];
	ci (*fp)(ci, ci) = addi;
	int k;

	__real__ w = ((__int128)0x1234 << 64) + 0xfffffffffffffff0; __imag__ w = -5;
	__real__ w2 = 0x20; __imag__ w2 = ((__int128)1 << 100) + 7;
	__real__ uw = ~(unsigned __int128)0; __imag__ uw = (unsigned __int128)1 << 127;
	__real__ uw2 = 2; __imag__ uw2 = (unsigned __int128)1 << 127;

	P(addc(c, c2)); P(addc(c, c)); P(addsc(sc, sc2)); P(adduc(uc, uc2)); P(adds(s, s2)); P(addus(us, us2));
	P(addi(i, i2)); P(addu(u, u2)); P(addl(l, l2)); P(addul(ul, ul2)); P(addll(ll, ll2)); P(fp(i2, i2)); P(conji(i));
	w3 = addw(w, w2); PW(w3);
	uw = adduw(uw, uw2); PW(uw);
	P(widen(c, sc, uc, s, us));
	putl(parts(c, sc, uc, s, us, i, u, l));
	P(addi(addc(c, c2), conji(addi(i, 1))));
	P(spill(l, l2, ll, 7, l, i, c, 1000, s));
	P(nine(i, c, s, i2, c2, s2, 1 + 1i, c, c2, s, 5 - 5i));
	st2.a = 11; st2.b = 13;
	P(mixed(1, i, 2.5, st2, c, 3.5f, l, 4, w, 5, s, 6.5 + 7.5i));

	ssc.c = 5; ssc.z = s; ssc = incsc(ssc); putl(ssc.c); P(ssc.z);
	ssi.z = i; ssi.n = 9; ssi = incsi(ssi); P(ssi.z); putl(ssi.n);
	ssl.z = l; ssl.n = 9; ssl = incsl(ssl); P(ssl.z); putl(ssl.n);
	ssm.a = c; ssm.b = s; ssm.c = i; ssm.d = l; ssm = incsm(ssm); P(ssm.a); P(ssm.b); P(ssm.c); P(ssm.d);
	ssm = incsm(gsm); P(ssm.a); P(ssm.b); P(ssm.c); P(ssm.d);
	ssa.a[0] = c; ssa.a[1] = c2; ssa.a[2] = 1 + 2i; ssa.b = uc; ssa = revsa(ssa);
	P(ssa.a[0]); P(ssa.a[1]); P(ssa.a[2]); P(ssa.b);
	uni.z = i; uni = negui(uni); P(uni.z); putl(uni.l); putl(uni.a[1]);
	ssw.z = w; ssw = incsw(ssw); PW(ssw.z);

	a[0] = i; a[1] = i2; a[2] = gci; a[3] = 1i;
	P(sumarray(a, 4));
	fill(b, 5);
	for (k = 0; k < 5; k = k + 1)
		P(b[k]);
	P(gci); P(gcs[1]); P(gcs[2]);

	P(vsum(""));
	P(vsum("i", i));
	P(vsum("c", c));
	P(vsum("s", s));
	P(vsum("l", l));
	P(vsum("w", w));
	P(vsum("csilnr", c, s, i, l, 3, 0.5));
	/* More than eight general registers: the rest is on the stack. */
	P(vsum("llllcsi", l, l2, ll, l, c, s, i));
	P(vsum("iiiiiiilci", i, i2, i, i2, i, i2, i, l, c, i2));
	P(vsum("nnnnnnnnic", 1, 2, 3, 4, 5, 6, 7, 8, i, c));
	P(vsum("rcrsrirlrw", 1.0, c, 2.0, s, 3.0, i, 4.0, l, 5.0, w));
	P(vsum("mtmi", gsm, ssi, gsm, i));
	P(vsum("wwww", w, w2, w, w2));
	P(vsum("nwlwlwc", 5, w, l, w2, l2, w, c));

	P(through(cb, c));
	P(pick(0)(s, s2)); P(pick(1)(s, s2));
	return 0;
}
