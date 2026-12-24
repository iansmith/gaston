/* The complex types with integer parts (GNU C): their spellings, sizes and
   layout, the types of expressions, conversions and the operators. gcc does
   not promote a complex operand: "_Complex char" arithmetic is done in char.
   intarith.c has the table of products and quotients. */
void putl(long v);
void putx(unsigned long v);
void puts_(const char *s);
void nl(void);

#define TYPE(e) _Generic((e), char: 1, signed char: 2, unsigned char: 3, short: 4, unsigned short: 5, \
	int: 6, unsigned: 7, long: 8, unsigned long: 9, long long: 10, unsigned long long: 11, \
	float: 12, double: 13, long double: 14, __int128: 15, unsigned __int128: 16, \
	_Complex char: 21, _Complex signed char: 22, _Complex unsigned char: 23, _Complex short: 24, \
	_Complex unsigned short: 25, _Complex int: 26, _Complex unsigned: 27, _Complex long: 28, \
	_Complex unsigned long: 29, _Complex long long: 30, _Complex unsigned long long: 31, \
	_Complex float: 32, _Complex double: 33, _Complex long double: 34, \
	_Complex __int128: 35, _Complex unsigned __int128: 36, default: 0)
/* The type and the size of an expression. */
#define T(e) (puts_(#e), puts_(" "), putl(TYPE(e) * 100 + sizeof(e)))
/* The parts of a value. */
#define P(z) (puts_(#z), puts_(" = "), putx((long long)__real__(z)), putx((long long)__imag__(z)), nl())

_Complex char cc;
_Complex signed char csc;
_Complex unsigned char cuc;
_Complex short cs;
_Complex unsigned short cus;
_Complex int ci;
_Complex unsigned cu;
_Complex long cl;
_Complex unsigned long cul;
_Complex long long cll;
_Complex unsigned long long cull;
_Complex float cf;
_Complex double cd;
_Complex long double cld;
_Complex __int128 ci128;
_Complex unsigned __int128 cu128;
/* Other spellings. */
int _Complex ci2;
__complex__ int ci3;
short _Complex unsigned cus2;
long _Complex long cll2;
_Complex signed cs2;
unsigned _Complex cu2;
const __complex signed char csc2 = 1;

char c;
signed char sc;
unsigned char uc;
short s;
int i;
unsigned u;
long l;
long long ll;
float f;
double d;
_Bool b;
__int128 i128;
enum e { E } en;
struct bf { unsigned n : 3; long w : 40; } bf;

struct { char a; _Complex char z; } s1;
struct { char a; _Complex short z; } s2;
struct { char a; _Complex int z; } s3;
struct { char a; _Complex long z; } s4;
struct { char a; _Complex __int128 z; } s5;

volatile _Complex int a = 7 + 3i, b2 = 2 - 5i, w = 0 + 2i, r = 3, zero = 0;
volatile _Complex signed char sa = 100 + 50i, sb = 3 + 7i;
volatile _Complex char ca = 200 + 50i, cb = 3 + 7i;
volatile _Complex unsigned ua = 7 + 3i, ub = 2 + 5i;
volatile _Complex long long la = 0x7000000000000000 + 5i;
volatile int x = 2, m = -2147483647 - 1;
volatile _Complex int big = 2000000000 + 2000000000i;
volatile double dv = 2.75;

static _Complex int id(_Complex int z) { return z; }
static int re(_Complex int z) { return z; }
static _Complex short narrow(_Complex int z) { return z; }
static _Complex long widen(_Complex char z) { return z; }
static _Complex double tod(_Complex int z) { return z; }
static _Complex int fromd(_Complex double z) { return z; }

int main(void)
{
	puts_("constants"); nl();
	T(2i); T(2ui); T(2li); T(2lli); T(2ulli); T(2iu); T(2jL); T(0x10i); T('a' * 1i);
	T(1 + 2i); T(1.0 + 2i); T(1.0f + 2i); T(1 + 2.0i); T(1L + 2i); T(1LL + 2i); T(1u + 2li); T(4294967295i); T(4294967296i);

	puts_("declarations"); nl();
	T(cc); T(csc); T(cuc); T(cs); T(cus); T(ci); T(cu); T(cl); T(cul); T(cll); T(cull); T(ci128); T(cu128);
	T(ci2); T(ci3); T(cus2); T(cll2); T(cs2); T(cu2); T(csc2);
	putl(sizeof s1); putl(sizeof s2); putl(sizeof s3); putl(sizeof s4); putl(sizeof s5);
	putl(_Alignof(_Complex char)); putl(_Alignof(_Complex short)); putl(_Alignof(_Complex int));
	putl(_Alignof(_Complex long)); putl(_Alignof(_Complex __int128));
	putl((char *)&__imag__ cs - (char *)&cs); putl((char *)&__imag__ cll - (char *)&cll);

	puts_("the type of an operation"); nl();
	T(cc + cc); T(cc * cc); T(cc / cc); T(-cc); T(~cc); T(+cc); T(cc + c); T(cc + 1); T(cc + s); T(c + cc); T(cc + b);
	T(cs + cs); T(cs + cc); T(cc + cs); T(cs + 1); T(cuc + cuc); T(cus * cus);
	T(cc + csc); T(csc + cc); T(cc + cuc); T(cuc + cc); T(csc + cuc); T(cuc + csc); T(cs + cus); T(cus + cs);
	T(ci + cu); T(cu + ci); T(ci + cl); T(ci + ll); T(cu + l); T(cll + cl); T(cl + cll); T(cull + cll); T(cul + cll); T(cll + cul);
	T(cul + cl); T(cl + cu); T(ci + f); T(ci + d); T(ci + cf); T(cl + cf); T(cll + f); T(ci + 1.0L); T(cc + cf); T(cd + ci);
	T(ci + en); T(ci + bf.n); T(cc + bf.n); T(cl + bf.w);
	T(ci128 + ci); T(ci + i128); T(cu128 + ci128); T(ci128 + cu128); T(cull + i128);
	T(1 ? ci : cc); T(1 ? ci : 1.0); T(1 ? cc : c); T(1 ? cc : cc); T(1 ? cs : cus); T(ci == ci); T(ci != 1); T(!ci);
	T(__real__ cc); T(__imag__ cs); T(__real__ ci); T(__real__ 2i); T(__imag__ 5); T(__imag__ c); T(__imag__ cu128);
	T(cc++); T(--cs); T(cc += 1); T(ci *= 2.5); T(i += ci); T(d *= ci); T(cc = 1.5); T((_Complex char)ci); T((cc, cs));
	T(id(cc)); T(re(ci)); T(narrow(ci)); T(widen(cc)); T(tod(ci)); T(fromd(cf));

	puts_("values"); nl();
	P(a); P(a * b2); P(a / b2); P(b2 / a); P(a / w); P(a / r); P(a / zero); P(a / 2); P(a / x); P(x / a); P(20 / a);
	P(a * 2i); P(a + 1); P(1 - a); P(a - 1); P(x * a); P(a * x); P(a + b2); P(a - b2); P(-a); P(~a); P(+a);
	P(sa * sb); P(sa / sb); P(sa + sa); P(sa * 3); P(sa - sb); P(-sa); P(~sa);
	P(ca * cb); P(ca / cb); P(ca + ca); P(-ca); P(~ca); P(ca - cb); P(cb - ca);
	P(ua * ub); P(ua / ub); P(ub / ua); P(ua - ub); P(-ua); P(1 - ua); P(ua / 3);
	P(big * big); P(big + big); P(big / a); P(la + la); P(la * 2); P(la / a); P(la / 3i);
	P(a * 0.5); P(a / 0.5); P(a + dv); P(dv - a); P(a * (1.5 + 0.5i)); P(a / (0.5 - 0.5i));

	puts_("conversions"); nl();
	P((_Complex int)(2.7 + 3.9i)); P((_Complex int)-2.7); P((_Complex char)(300 + 513i)); P((_Complex signed char)(200 + 127i));
	P((_Complex double)a); P((_Complex float)sa); P((_Complex unsigned char)a); P((_Complex long)ca); P((_Complex long)sa);
	P((_Complex int)dv); P((_Complex unsigned)-1); P((_Complex __int128)a); P((_Complex int)(_Complex __int128)big);
	P(id(5)); P(id(dv)); P(id(1.5 + 2.5i)); P(narrow(70000 + 3i)); P(widen(sa)); P(widen(-1)); P(tod(a)); P(fromd(dv)); P(fromd(a));
	putl(re(a)); putl((int)a); putl((short)big); putl((long)la); putl((double)a == 7.0); putl((char)(300 + 2i));
	putl((_Bool)w); putl((_Bool)zero); putl((_Bool)r); putl(!a); putl(!zero); putl(a && w); putl(zero || r); putl(zero ? 1 : 2);

	puts_("equality"); nl();
	putl(a == a); putl(a == 7); putl(a != 7 + 3i); putl(7 + 3i == a); putl(r == 3); putl(3.0 == r); putl(a == 7.0 + 3.0i);
	putl(ca == 200 + 50i); putl(sa == ca); putl(ua == a); putl(zero == 0); putl(zero != 0.0);

	puts_("assignments"); nl();
	{
		_Complex int t = a;
		int k = 10;
		double e = 2.5;
		_Complex char n = 250 + 3i;
		_Complex unsigned char *p = (_Complex unsigned char *)&n;

		t++; P(t); t--; --t; P(t); P(t++); P(++t); P(t--);
		t += 2i; P(t); t *= 2; P(t); t /= 2 + 0i; P(t); t -= 1.5; P(t); t *= 0.5; P(t); t /= 0.5 + 0.5i; P(t);
		t = 5; P(t); t = dv; P(t); t = 1.9 - 2.9i; P(t); __real__ t = 40; __imag__ t += 2; P(t); t = ~t; P(t);
		k += a; putl(k); k *= b2; putl(k); k /= a; putl(k); e *= a; putl(e * 2);
		n += 10; P(n); n++; P(n); n *= n; P(n); P(*p); n = 1 ? 3i : 4; P(n);
		t = x ? a : 1; P(t); t = x ? 2.5 : a; P(t); P(x ? ca : sa); P((t = 3, t += 1i, t));
	}
	return 0;
}
