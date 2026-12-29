/* The types that macOS has otherwise than Linux, in code and in constants:
 * char is signed, wchar_t is int, long double is double. What clang prints
 * for macOS is what gaston must print. */
void putl(long v);
void putd(double v);

typedef __WCHAR_TYPE__ wchar_t;

struct bits { char a : 4; char b : 8; unsigned char c : 4; };
struct ld { char a; long double b; char c; };

/* constant expressions, which the compiler computes */
static char high = '\xf0';
static int from_char = '\xf0';
static long widened = (char)0x80;
static int shifted = (char)-64 >> 2;
static int compared = (char)200 < 0;
static int divided = (char)0xf7 / 2;
static wchar_t wide = L'\xffffffff';
static long wide_long = L'\xfffffff0';
static int wide_compared = L'\xffffffff' < 0;
static wchar_t wide_text[] = L"a\xfffffffe\u00e9";
static char text[] = "\xff\x80z";
static long double quad = 1.0L / 3;
static int sizes[] = { sizeof(wchar_t), sizeof(L'a'), sizeof(long double), _Alignof(long double), sizeof(struct ld),
                       sizeof(1.0L), sizeof(wide_text), (char)-1 < 0 ? 11 : 22, (wchar_t)-1 < 0 ? 33 : 44 };
enum { from_enum = '\xe0' * 2 };
static char table[(char)3 + 2];

#if '\xff' < 0
#define PP_CHAR 1
#else
#define PP_CHAR 0
#endif
#if L'\xffffffff' < 0
#define PP_WIDE 1
#else
#define PP_WIDE 0
#endif

static long via_switch(char c)
{
	switch (c) {
	case '\xfe': return 1;
	case 'a': return 2;
	case -3: return 3;
	}
	return 0;
}

int main(void)
{
	volatile char c = 200; /* -56 */
	volatile unsigned char u = 200;
	volatile signed char s = 200;
	volatile wchar_t w = 0xfffffff0;
	volatile long double x = 10, y = 3;
	volatile int big = 0x12345;
	struct bits b;
	char local[4] = "\xff\x80z";
	unsigned i;

	/* in code */
	putl(c); putl(u); putl(s);
	putl(c < 0); putl(c == s); putl(c == u);
	putl(c >> 2); putl(c / 3); putl(c % 7); putl(c * 2); putl(-c); putl(~c); putl(c + 0u > 0);
	putl((long)c); putl((unsigned long)c); putl((unsigned)c); putl((short)c); putl((unsigned short)c);
	putd(c); putd((float)c);
	c = big; putl(c);
	c = -1.5; putl(c);
	c++; putl(c); c += 127; putl(c); c -= 300; putl(c);
	putl((char)big); putl((char)(big >> 4) < 0);
	putl(local[0]); putl(local[1]); putl(local[0] < local[2]);
	putl(text[0]); putl(text[1]); putl("\xff"[0]); putl("\xff"[0] < 0);
	b.a = 9; b.b = 200; b.c = 9;
	putl(b.a); putl(b.b); putl(b.c);
	putl(via_switch(254)); putl(via_switch('a')); putl(via_switch(-3)); putl(via_switch(3));

	putl(w); putl(w < 0); putl(w >> 4); putl(w / 2); putl((long)w); putl((unsigned long)w); putd(w);
	putl(L"\xfffffff0"[0]); putl(L"\xfffffff0"[0] < 0);
	for (i = 0; i < sizeof(wide_text) / sizeof(wide_text[0]); i++)
		putl(wide_text[i]);

	putd(x / y); putd((double)(x / y) == (double)x / (double)y); putd(quad); putd(quad == 1.0 / 3);
	putl(sizeof(x)); putl(sizeof(x + 1)); putl(__builtin_offsetof(struct ld, c));

	/* in constants */
	putl(high); putl(from_char); putl(widened); putl(shifted); putl(compared); putl(divided);
	putl(wide); putl(wide_long); putl(wide_compared);
	for (i = 0; i < sizeof(sizes) / sizeof(sizes[0]); i++)
		putl(sizes[i]);
	putl(from_enum); putl(sizeof(table));
	putl(PP_CHAR); putl(PP_WIDE);
	
#ifdef __CHAR_UNSIGNED__
	putl(1);
#else
	putl(0);
#endif
	return 0;
}
