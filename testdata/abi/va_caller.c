#include "va.h"
void putl(long v);
void putd(double d);

int main(void)
{
	struct c3 c3; struct l2 l2; struct l3 l3, r; struct c17 c17; struct f3 f3; struct d2 d2; struct d5 d5;
	wide w;
	i128 q;
	float f;
	char ch;
	short sh;
	int i;

	c3.a = 1; c3.b = 2; c3.c = 3;
	l2.a = 5000000000; l2.b = -7;
	l3.a = 1; l3.b = 2; l3.c = 3;
	for (i = 0; i < 17; i++) c17.a[i] = i;
	f3.a = 1.5f; f3.b = 2.5f; f3.c = 3.5f;
	d2.a = 10.25; d2.b = 20.5;
	d5.a = 1; d5.b = 2; d5.c = 3; d5.d = 4; d5.e = 5;
	MAKE(w, 6.5);
	q = 9; q = (q << 64) + 4;
	f = 0.75f; ch = 65; sh = -300;

	show("c", -5);
	show("culsd", -1, 4000000000u, -5000000000, "hi", 2.5);
	/* promoted arguments */
	show("dccd", f, ch, sh, f);
	/* more than eight, pointers integers and doubles mixed */
	show("scdlscdlscdlscdlsd", "ab", 1, 1.5, 11L, "cd", 2, 2.5, 22L, "ef", 3, 3.5, 33L, "gh", 4, 4.5, 44L, "ij", 5.5);
	show("dddddddddddc", 1.0, 2.0, 3.0, 4.0, 5.0, 6.0, 7.0, 8.0, 9.0, 10.0, 11.0, 12);
	show("ccccccccccccd", 1, 2, 3, 4, 5, 6, 7, 8, -9, 10, -11, 12, 13.5);
	/* 16-byte alignment in registers and on the stack */
	show("qcqcqcqcw", q, 1, q, 2, q, 3, q, 4, w);
	show("wdwdwdwdwdwc", w, 1.5, w, 2.5, w, 3.5, w, 4.5, w, 5.5, w, 6);
	/* structs, before and after the registers run out */
	show("32BCfDE", c3, l2, l3, c17, f3, d2, d5);
	show("c2c2c23Bcc2", 1, l2, 2, l2, 3, l2, c3, l3, 4, 5, l2);
	show("fdfdDcfDd", f3, 1.5, f3, 2.5, d2, 7, f3, d2, 3.5);
	shownamed(1, 2.5, l2, 3.5f, f3, "cdsd2fc", 8, 9.5, "xy", 10.5, l2, f3, 11);
	showfull(1, 2, 3, 4, 5, 6, 7, 8, 9, 1, 2, 3, 4, 5, 6, 7, 8, 9, "cdsqdw", 21, 22.5, "zz", q, 23.5, w);
	putl(twice(4, 1, 2, 3, 4)); putl(twice(11, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11));
	putl(steps(3, 1L, 2L, 3L)); putl(steps(10, 1L, 2L, 3L, 4L, 5L, 6L, 7L, 8L, 9L, 10L));
	r = vastruct(3, 100L, 200.0, 300); putl(r.a + r.b + r.c);
	putd(vadbl(1.5, 2.5, 3.5, 4.5, 5.5, 6.5, 7.5, 8.5, 9.5, 10.5, 0.0));
	viaptr(show);
	return 0;
}
