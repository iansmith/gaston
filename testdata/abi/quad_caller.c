#include "quad.h"
void putl(long v);
void putq(ld x);

ld own[3] = { 1.0L / 3, 2.0L / 3, 1e-30L };
ld third(ld x) { return x / 3; }

int main(void)
{
	ld a = third(1), b = third(2), c = third(-5), d = third(1e30L);
	putq(narrow(3, a, 0.1f, b, c, d, a * b, a - c, 5.5L, 7, b * d, 'x', 1e-20L));
	struct q1 s1 = { a };
	putq(one(s1).a);
	struct q2 s2 = { b, c }, r2 = two(a, s2, 0.1);
	putq(r2.a); putq(r2.b);
	struct q4 s4 = { { a, b, c, d } }, r4 = four(s2, r2, s4, 1e-3L);
	for (int i = 0; i < 4; i++) putq(r4.a[i]);
	struct q5 s5 = { { a, b, c, d, a * d } };
	s5 = five(s5, 0.7L);
	for (int i = 0; i < 5; i++) putq(s5.a[i]);
	struct cq m = { 'a', c, 100 };
	struct qd qd = { d, 0.3 };
	m = mixedq(2, m, qd, 5, a);
	putl(m.c); putq(m.q); putl(m.i);
	struct qc s3 = { __builtin_complex(a, b), c };
	s3 = three(s3, __builtin_complex(c, d));
	putq(__real__ s3.z); putq(__imag__ s3.z); putq(s3.q);
	union qu u; u.two.a = a; u.two.b = b;
	u = unionq(u, c);
	putq(u.q); putq(u.two.b);
	union ql ul; ul.q = d;
	ul = unionl(3, ul, a);
	putq(ul.q);
	cl z = complexq(__builtin_complex(a, b), c, __builtin_complex(b, d));
	putq(__real__ z); putq(__imag__ z);
	putq(pickq(0)(a, b)); putq(pickq(1)(a, b));
	for (int i = 0; i < 3; i++) putq(gq[i] * own[i]);
	gcq.q += a;
	putl(gcq.c); putq(gcq.q); putl(gcq.i);
	putl(sizeof(struct cq)); putl(sizeof(struct qd)); putl(_Alignof(struct cq)); putl(__builtin_offsetof(struct cq, q));
	showq("qiqdq", a, 1, b, 0.1, c);
	showq("z2qi", z, s2, d, 9);
	showq("24q2q", s2, s4, a, s2, b);       /* the second aggregate fits, then the registers are gone */
	showq("5imuiuq", s5, 1, m, ul, 2, ul, a);
	showq("qqqqqqqqqiqd", a, b, c, d, a, b, c, d, a, 5, b, 0.2);
	showq("iuiuiuiuiu", 1, ul, 2, ul, 3, ul, 4, ul, 5, ul);
	return 0;
}
