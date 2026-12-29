void putl(long v);
long sc(signed char a); long uc(unsigned char a); long ss(short a); long us(unsigned short a); long bb(_Bool a);
long many(long a,long b,long c,long d,long e,long f,long g,long h, signed char i, unsigned short j, short k);
signed char rsc(long x); unsigned char ruc(long x); short rss(long x); unsigned short rus(long x); _Bool rb(long x);
struct bf { int a:5; unsigned b:7; long c:11; };
long v(int n, ...);
long (*volatile psc)(signed char) = sc;
long old();
int main(void)
{
	volatile long x = 0x123456789abcdef0;
	long y = x;
	struct bf s; s.a = y >> 4; s.b = y >> 8; s.c = y >> 12;
	putl(sc(y)); putl(uc(y)); putl(ss(y)); putl(us(y)); putl(bb(y));
	putl(sc((signed char)y + 1)); putl(uc((unsigned char)(y >> 3))); putl(ss((short)(y * 3))); putl(us(~y));
	putl(sc(s.a)); putl(uc(s.b)); putl(ss(s.c));
	putl(psc(y >> 5));
	putl(many(1,2,3,4,5,6,7,8, y >> 1, y >> 2, y >> 3));
	putl(sc(y ? y >> 7 : 3));
	putl(sc((y >>= 9, y))); 
	y = x;
	putl((long)rsc(y)); putl((long)ruc(y)); putl((long)rss(y)); putl((long)rus(y)); putl((long)rb(y));
	putl((unsigned long)(unsigned)rsc(y >> 3) + (unsigned long)(unsigned)rss(y >> 7));
	putl(v(3, (signed char)(y >> 1), (short)(y >> 2), (unsigned char)(y >> 3)));
	putl(old((signed char)(y >> 1), (short)(y >> 2), (unsigned char)(y >> 3)));
	return 0;
}
