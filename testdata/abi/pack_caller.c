/* Structs under #pragma pack between the two compilers: by value and as
   results (in registers and by reference), behind pointers, with bit-fields,
   and as globals that one file defines and the other reads and writes. */
#include "pack.h"
#include <stddef.h>
void putl(long v);
void putd(double d);

struct p9 g9[3] = {{1, 1.5}, {2, 2.5}, {3, 3.5}};
struct pbits gbits = {7, -2, 123456789, 0xfedcba9876, 'e'};
struct plain gplain = {'p', {4, 4.25}, {5, 55, 6, 66}, 77};

int main(void)
{
	struct p9 a = {9, 0.25}, r9;
	struct p17 b = {17, 1000, -2000}, r17;
	struct pf f = {1.5f, 2.5f}, rf;
	struct pbits bits = {1, 3, -536870912, 0xffffffffffUL, 5}, rb;
	struct pnest n = {3, {1, 1.0}, 40}, rn;
	struct p2 x = {1, 2, 3, 4}, y = {10, 20, 30, 40}, r2, two[2] = {{1, 2, 3, 4}, {5, 6, 7, 8}};
	struct p4 r4;
	union u4 u, ru;

	putl(sizes());
	putl(offsetof(struct p9, d)); putl(offsetof(struct p2, l)); putl(offsetof(struct p4, q)); putl(_Alignof(union u4));
	r9 = twice9(a); putl(r9.tag); putd(r9.d);
	r17 = swap17(b); putl(r17.tag); putl(r17.a); putl(r17.b);
	rf = turnf(f); putd(rf.x); putd(rf.y);
	rb = rebits(bits); putl(rb.c); putl(rb.low); putl(rb.mid); putl(rb.wide); putl(rb.end);
	rn = renest(n, a); putl(rn.c); putl(rn.in.tag); putd(rn.in.d); putl(rn.s);
	r2 = add2(x, y); putl(r2.c); putl(r2.i); putl(r2.d); putl(r2.l);
	r4 = fill4('q', 6.5, -8); putl(r4.c); putd(r4.d); putl(r4.i);
	u.l = 0x4142; ru = pick4(u, 0); putl(ru.l); ru = pick4(u, 1); putd(ru.d);
	putl(walk9(g9, 3)); *field9(&g9[2]) = 30.5; putd(g9[2].d); putl((char *)field9(g9) - (char *)g9);
	*field2(two) = -80; putl(two[1].l); putl((char *)field2(two) - (char *)two);
	putl(many(1, a, 2, x, b, f, g9[0], y));
	putl(globals()); putd(g9[1].d); putl(gbits.mid); putl(gbits.wide); putl(gplain.b.l);
	return 0;
}
