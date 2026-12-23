/* Integer arithmetic, conversions and promotions at every width. */
extern int printf(const char *fmt, ...);
int I(int x) { return x; } unsigned U(unsigned x) { return x; } long L(long x) { return x; } unsigned long UL(unsigned long x) { return x; }
short S(short x) { return x; } typedef unsigned short ushort_t; unsigned short US(ushort_t x) { return x; } signed char C(signed char x) { return x; } unsigned char UC(unsigned char x) { return x; }
int gi; unsigned gu; short gs; unsigned short gus; signed char gc; unsigned char guc; long gl; unsigned long gul;
struct s { signed char c; unsigned char uc; short s; unsigned short us; int i; unsigned u; long l; unsigned long ul; } st;
#define P(e) printf("%s = %ld\n", #e, (long)(e))
int main(void) {
	int i = 2147483647, j = -2147483647 - 1, k = -7; unsigned u = 4294967295u, v = 5; long l = -9; unsigned long ul = -1;
	short s = 32767; unsigned short us = 65535; signed char c = 127; unsigned char uc = 255;
	P(i + 1); P(j - 1); P(i * 3); P(i << 1); P(-j); P(~u); P(~k); P(u + 1); P(v - 6); P(u * u); P(u << 4); P(-v); P(-u);
	P(j / -1L); P(k / 2); P(k % 3); P(k / v); P(k % v); P(u / v); P(u % v); P(k >> 1); P(u >> 1); P((unsigned)k >> 28); P(ul >> 60); P(l >> 1); P(ul / 10); P(ul % 10); P(l / 2); P(l % 4);
	P(k < v); P(k > v); P(k == (int)4294967289u); P(k < l); P(l < v); P(l < ul); P(k == ul); P(-1 == u); P(-1L == u); P(-1 < 0u); P(ul == -1); P(u == ul); P(uc == (signed char)-1); P(us == (short)-1);
	P(s + 1); P(us + 1); P(c + 1); P(uc + 1); P(-us); P(~uc); P(~c); P(us * us); P(us << 16); P(uc << 24); P(us - 65536); P((unsigned short)(us + 1)); P((short)us); P((signed char)uc); P((unsigned char)-1); P((short)40000); P((int)3000000000u); P((int)0x123456789abcdefL); P((unsigned)-1L); P((unsigned)l); P((long)u); P((long)k); P((unsigned long)k == ul - 6);
	P(s = 40000); P(s); P(us = -2); P(us); P(c = 200); P(c); P(uc = -56); P(uc); P(i = 0x1ffffffffL); P(i); P(u = -1L); P(u); P(l = u); P(l = i); P(ul = k); P(ul == -7UL);
	s = 32767; s++; P(s); s--; P(s); P(s++); P(s); P(++s); P(--s); us = 65535; P(us++); P(us); P(--us); c = 127; P(c++); P(c); P(--c); uc = 0; P(uc--); P(uc); P(++uc); i = 2147483647; P(i++ < 0); P(i); u = 0; P(u--); P(u); P(++u);
	i = 7; i += 4294967295u; P(i); i -= 10L; P(i); i *= 1000000007; P(i); i /= 3u; P(i); i %= 7; P(i); i <<= 30; P(i); i >>= 29; P(i); u = 1; u -= 2; P(u); u >>= 4; P(u); u <<= 8; P(u); u /= -3; P(u); s = 1000; s *= 1000; P(s); s >>= 2; P(s); s |= 0x18000; P(s); s ^= -1; P(s); us = 7; us -= 9; P(us); us %= 100; P(us); c = 100; c += 100; P(c); c *= 2; P(c); uc = 200; uc += 100; P(uc); uc <<= 3; P(uc); uc = ~uc; P(uc); l = 1; l <<= 40; P(l); l |= u; P(l); ul = 5; ul -= 6; P(ul / 2); uc = 200; uc = uc << 1 >> 1; P(uc);
	P(I(0x100000005L)); P(U(-1)); P(L(u)); P(UL(-1) >> 1); P(S(70000)); P(US(-1)); P(C(255)); P(UC(-1)); P(L(k)); P(UL(k) == -7UL); P(C(1000) + UC(1000));
	gi = 0x1fffffffeL; P(gi); gu = -2; P(gu); gs = 98304; P(gs); gus = -5; P(gus); gc = 384; P(gc); guc = 511; P(guc); gl = gu; P(gl); gul = gi; P(gul + 2); gi++; gi++; P(gi); gu += 7; P(gu); gs--; P(gs); gus += 10; P(gus); gc--; P(gc); guc++; P(guc); P(gs++ + gs * 0);
	st.c = 200; P(st.c); st.uc = 300; P(st.uc); st.s = 65535; P(st.s); st.us = -1; P(st.us); st.i = 0x180000000L; P(st.i); st.u = -1; P(st.u); st.l = st.u; P(st.l); st.ul = st.i; P(st.ul >> 63); P(st.c += 100); P(st.uc -= 50); P(st.s <<= 15); P(st.us++); P(st.us); P(--st.i); P(st.u += 2); P(st.u); P(st.i >>= 3); P(st.c == st.uc); P(st.c++ * 0 + st.c); 
	P(sizeof(int) - 5 > 0); P(sizeof(c + c)); P(sizeof(1L)); P(sizeof(1u)); P(sizeof(4294967295)); P(sizeof(0xffffffff)); P(sizeof(1 ? c : uc)); P(sizeof(-c)); P(sizeof(!l)); P(sizeof(us << 1L)); P(sizeof 2147483648); P(sizeof 0x80000000); P(sizeof(1.0f)); P(sizeof(1.0f * 2)); P(sizeof(1.0f+1.0)); P(sizeof('a')); P(sizeof(sizeof(int)));
	P(1 ? -1 : 0u); P(0 ? 1u : k); P(1 ? k : 1L); P(v ? -1 : 0UL); P((1 ? -1 : 0u) > 0); P(-2147483648 < 0); P(2147483648 > 0); P(-0x80000000 > 0); P(0xffffffff + 1); P(0xffffffffu + 1); P(4294967295 + 1); P(1 << 31); P(1u << 31); P(1L << 31); P(!v); P(!!u); P(!0L); P(+uc); P(+c); P(-(unsigned char)1); P((c, uc));
	switch ((unsigned char)300) { case 44: P(44); break; default: P(0); } switch (u) { case -1: P(1); break; default: P(2); } u = -1; switch (u) { case -1: P(1); break; default: P(2); } l = 0x100000001; switch (l) { case 1: P(1); break; case 0x100000001: P(3); } switch ((signed char)uc) { case -1: P(5); break; default: P(6); }
	P(i && u); i = 0; if (u + 1) P(1); else P(0); while (u + 1) break; P((unsigned char)(uc + 256) == uc); P(k % 2 == -1); P((k & 0xff) == 249); P(k | 0x80000000u); P((k ^ u)); P(v - 6 > 0); P((int)(v - 6) > 0); P(uc - 256 < 0); P((long)(v - 6)); P((short)(signed char)-1);
	return 0;
}
