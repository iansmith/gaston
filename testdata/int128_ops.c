/* __int128 arithmetic, shifts, comparison and conversion. */
extern int printf(const char *fmt, ...);
union db { double d; unsigned long u; }; static unsigned long B(double d) { union db b; b.d = d; return b.u; }
typedef unsigned __int128 u128; typedef __int128 i128;
static void pp(u128 *x) { printf("%016lx%016lx\n", (unsigned long)(*x >> 64), (unsigned long)*x); }
#define p(e) do { u128 t_ = (e); pp(&t_); } while (0)
int main(void) {
	u128 a = 0x123456789abcdef1UL; i128 s; int n; double d; float f; long l = -5; unsigned int ui = 0xfffffff0u; int i = -7;
	static const double ds[] = {0.0, 1.5, 1e10, 1.8446744073709552e19, 3e25, 1.7e38};
	a = a * a * 1234567u; p(a);
	for (n = 0; n < 128; n += 13) { p(a << n); p(a >> n); s = -(i128)(a >> 1); p(s >> n); }
	p(a << 64); p(a >> 64); s = -(i128)(a >> 1); p(s >> 64); p(s>>127); p(a<<0);
	d = (double)a; printf("%lx\n", B(d)); f = (float)a; printf("%lx\n", B(f));
	d = (double)s; printf("%lx\n", B(d));
	a = ((u128)1 << 64) + 1; for (n = 0; n < 63; n += 7) { d = (double)(a << n); f = a << n; printf("%lx %lx\n", B(d), B(f)); d = (double)((((u128)1 << 53) + 1 << n) + 1); printf("%lx\n", B(d));}
	d = (double)(u128)77; printf("%g\n", d); d = (double)(i128)-77; printf("%g\n", d);
	for (n = 0; n < 6; n++) { a = (u128)ds[n]; p(a); s = (i128)-ds[n]; p(s); }
	s = l; p(s); a = l; p(a); s = ui; p(s); a = i; p(a); s = i; p(s * s); p(s * ui); p(s + 1L); p(~s); p(-s);
	p(s & 0xffff); p(s | 1); p(s ^ -1); i = s < 0; printf("%d %d %d %d\n", i, s > 0, a > 5, s == -7);
	i = s ? 3 : 4; printf("%d %d\n", i, !s); s = 0; printf("%d %d\n", s ? 1 : 0, !s);
	if (a) printf("a\n"); while (s) break; s++; p(s); s--; p(s); --s; p(s); s += 10; p(s); s *= -3; p(s); s <<= 70; p(s); s >>= 65; p(s);
	i = (int)s; printf("%d\n", i); { unsigned char c = s; printf("%d\n", c); }
	a = l ? a : 1; p(a); a = l > 0 ? a : 1; p(a); p(s--); p(s);
	/* Above the largest float the result is infinite, or the largest: a tie goes to even. */
	a = ~(u128)0; printf("%lx %d\n", B((float)a), (float)a > 3.5e38); printf("%lx\n", B((float)(a << 103)));
	printf("%lx %lx\n", B((float)(a << 103 << 1)), B((float)((a << 103) - 1))); printf("%lx\n", B((double)a));
	return 0;
}
