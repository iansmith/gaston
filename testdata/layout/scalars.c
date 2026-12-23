/* Conversions to _Bool, signed and plain char, bit-fields, wide strings. */
int printf(const char *, ...);
typedef signed char sc;
struct flags { _Bool a : 1; unsigned b : 1; int c : 1; signed char d : 4; unsigned short e : 9; int f : 9; };
struct two { long a : 33; long b : 31; unsigned long c : 7; };
_Bool tobool(int x) { return x; }
_Bool dbool(double x) { return x; }
_Bool pbool(void *p) { return p; }
sc tosc(int x) { return x; }
int argb(_Bool b, sc c, char d) { return b * 10000 + c * 10 + (d > 127); }
_Bool gb1 = 5, gb2 = 0.25, gb3 = &gb1, gb4 = 0;
sc gs = -100; char gc = 200;
unsigned gw[4] = L"abc";
int wlen(const unsigned *s) { int n = 0; while (*s++) n++; return n; }

int main(void)
{
	_Bool b = 8, c, arr[3] = {2, 0, 0.5}, *p = arr;
	struct flags f = {0};
	struct two t = {-1, 5, 100};
	int i = 256;
	sc s = -5;
	char pc = -5;
	const unsigned *w = L"€" "x" L"\x1f600";
	unsigned short u16s[] = u"aé";

	printf("%d %d %d %d %d\n", b, arr[0], arr[1], arr[2], (int)sizeof arr);
	c = i; printf("%d", c); c = 0.1; printf("%d", c); c = &i; printf("%d", c); c = !i; printf("%d", c);
	c = (_Bool)4096; printf("%d", c); c = (__int128)1 << 100; printf("%d\n", c);
	printf("%d %d %d %d %d\n", tobool(256), tobool(0), dbool(0.001), pbool(&i), pbool(0));
	b = 0; b--; printf("%d", b); b--; printf("%d", b); b++; b++; printf("%d", b); b += 255; printf("%d", b);
	b -= 1; printf("%d", b); b = 1; b *= 0.5; printf("%d", b); b |= 6; printf("%d", b); b ^= 1; printf("%d\n", b);
	b = 1; printf("%d %d %d %d\n", -b, ~b, b + b, (b + b) == 2); c = -b; printf("%d\n", c);
	p[1] = 77; printf("%d %d %d\n", p[0], p[1], p[2]);
	printf("%d %d %d %d %d %d %d\n", gb1, gb2, gb3, gb4, gs, gc, (int)sizeof gb1);
	printf("%d %d %d %d\n", s, pc, s < 0, pc < 0);
	s += 127; printf("%d ", s); s += 10; printf("%d ", s); s = 200; printf("%d ", s); pc = 200; printf("%d\n", pc);
	printf("%d %d %d\n", tosc(130), (sc)255, (char)255);
	printf("%d %d\n", argb(4, -3, -3), argb(0, 130, 100));
	f.a = 2; f.b = 3; f.c = 1; f.d = 9; f.e = 1000; f.f = 300;
	printf("%d %d %d %d %d %d %d\n", f.a, f.b, f.c, f.d, f.e, f.f, (int)sizeof f);
	f.a = 0; f.e++; f.d -= 3; printf("%d %d %d %d %d %d\n", f.a, f.b, f.c, f.d, f.e, f.f);
	printf("%ld %ld %d %d\n", (long)t.a, (long)t.b, (int)t.c, (int)sizeof t);
	printf("%d %x %x %x %x\n", wlen(w), w[0], w[1], w[2], w[3]);
	printf("%d %x %x %d\n", wlen(gw), gw[2], gw[3], (int)sizeof L"xyz");
	printf("%d %x %x %x\n", (int)sizeof u16s, u16s[0], u16s[1], u16s[2]);
	printf("%s\n", "a" "\x41\101" "\tb");
	return 0;
}
