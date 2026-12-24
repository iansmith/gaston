/* An enum that is referred to before it is defined (GNU C) may be defined
   wherever a type is written: in a declaration, a cast, a sizeof, a member,
   after a label. What was declared with it before is used with the complete
   type from there on. */
int printf(const char *, ...);
enum in_sizeof *sp;
extern enum in_sizeof so;
int sz = (int)sizeof(enum in_sizeof { S0 = 1L << 40, S1 });
enum in_sizeof so = S1;
enum in_member *mp;
struct holder { struct { enum in_member { M0 = -3, M1 } m; } in; enum in_member *p; } h = {{M0}, &h.in.m};
enum in_ret *rp;
enum in_ret { R0 = 7, R1 } ret(void) { return *rp; }
enum in_ret rv = R1;
enum in_typedef *tp;
extern enum in_typedef to;
typedef enum in_typedef { T0, T1 = 300 } T;
T to = T1;
static int local(int n) {
	enum a *ap;
	enum b *bp, **bpp = &bp;
	enum c *cp;
	enum d *dp;
	static enum a { A0 = 40, A1 } av = A1;
	ap = &av;
	n += (int)sizeof(enum b { B0 = -1L << 40, B1 });
	enum b bv = B1;
	bp = &bv;
again:
	n += (enum c { C0 = 2, C1 })1 + C1;
	switch (n) {
	default:;
		enum c cv = C1;
		cp = &cv;
		n += *cp;
	}
	if (n < 20)
		goto again;
	struct { enum d { D0 = 1L << 33, D1 } m; } dv = {D1};
	dp = &dv.m;
	printf("%d %d %d %d\n", *ap, (int)sizeof **bpp, **bpp == B1, (int)(*dp - D0));
	return n;
}
int main(void) {
	sp = &so, mp = h.p, rp = &rv, tp = &to;
	printf("%d %d %d %d\n", sz, (int)sizeof *sp, (int)sizeof so, *sp == S1);
	printf("%d %d %d\n", *mp, *h.p < 0, (int)sizeof *mp);
	printf("%d %d %d %d\n", ret(), *tp, (int)sizeof(T), to);
	printf("%d\n", local(1));
	return 0;
}
