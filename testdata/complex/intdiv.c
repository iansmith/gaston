/* A quotient of complex integers whose divisor gcc knows to have no real part
   is computed as (a+bi) / (di) = b/d - (a/d)i, not by the general method:
   with unsigned parts, or with the most negative value, the two differ. gcc
   knows it of an imaginary constant, of what is made of such constants, of a
   const object at file scope initialized with one, and of a local variable
   that holds nothing else. Every other divisor takes the general method, even
   if its real part is zero when the program runs. */
void putl(long v);
void putx(unsigned long v);
void puts_(const char *s);
void nl(void);

#define P(z) (puts_(#z), puts_(" = "), putx((long long)__real__(z)), putx((long long)__imag__(z)), nl())

volatile _Complex unsigned ua = 7 + 3i;
volatile _Complex int ia = -2147483647 - 1 + 5i;
volatile _Complex unsigned char ca = 200 + 7i;
volatile _Complex long la = -9223372036854775807L - 1 + 5i;
volatile unsigned x = 2;
_Complex unsigned gw = 2i;
static _Complex unsigned sw = 2i;
static const _Complex unsigned cw = 2i;
const _Complex unsigned gc = 2i;
const _Complex unsigned gc2 = { 2i };
const _Complex unsigned gcr = 2;
const _Complex unsigned gcz = 0;
const volatile _Complex unsigned gcv = 2i;
extern const _Complex unsigned ext;
enum { E1 = 1 };

static _Complex unsigned quot(_Complex unsigned z, _Complex unsigned w) { return z / w; }
static _Complex unsigned two_i(void) { return 2i; }
static void sink(void *p) { }

int main(void)
{
	puts_("constants"); nl();
	P(ua / 2i); P(ua / (0 + 2i)); P(ua / -2i); P(ua / ~2i); P(ua / +2i); P(ua / (2i + 3i)); P(ua / (5i - 3i));
	P(ua / (2 * 1i)); P(ua / (1i * 2)); P(ua / (x * 2i)); P(ua / (2i * x)); P(ua / (2i * 2i)); P(ua / (2i / 1));
	P(ua / (_Complex unsigned long)2i); P(ua / (_Complex unsigned)(_Complex double)2i); P(ua / (_Complex unsigned)2.0i);
	P(ua / (2i, 2i)); P(ua / (x, 2i)); P(ua / (x ? 2i : 3i)); P(ua / (1 ? 2i : 3i)); P(ua / (2 + 0i)); P(ua / (0 + 0i + 2i));
	P((7u + 3ui) / 2ui); P((7u + 3ui) / (2u + 5ui)); P(ia / -1i); P(ia / 2i); P(ca / 3i); P(ca / (_Complex unsigned char)3i); P(la / -1i); P(la / 3li);
	P(quot(ua, 2i)); P(ua / two_i());

	puts_("objects"); nl();
	{
		static const _Complex unsigned lsc = 2i;
		const _Complex unsigned lc = 2i;
		volatile _Complex unsigned v = 2i;
		register _Complex unsigned reg = 2i;
		_Complex unsigned brace = { 2i };

		P(ua / gw); P(ua / sw); P(ua / cw); P(ua / gc); P(ua / gc2); P(ua / gcr); P(ua / gcz); P(ua / gcv); P(ua / ext);
		P(ua / lsc); P(ua / lc); P(ua / v); P(ua / reg); P(ua / brace);
	}

	puts_("local variables"); nl();
	{
		_Complex unsigned a = 2i, b = 2i, d, e = 2i, f, h = 2i, k, m = 2i, n = 2i, o = 2i, q = two_i(), r = 2i, s = 2i, t, w3 = x * 2i, w4 = 0;
		_Complex int si = -1i;
		_Complex unsigned char uc = 3i;

		P(ua / a);
		t = a; P(ua / t);
		P(ua / w3);
		__imag__ w4 = 2; P(ua / w4);
		d = 2i; P(ua / d);
		if (x) e = 3i; P(ua / e);
		if (x) k = 2i; P(ua / k);
		sink(&h); P(ua / h);
		P(ua / q);
		m += 2i; P(ua / m); m *= 3; P(ua / m); m *= x; P(ua / m); m -= 1i; P(ua / m);
		n++; P(ua / n);
		__imag__ o = 5; P(ua / o);
		{ int i; for (i = 0; i < 2; i++) { P(ua / r); r = r * 2; } }
		{ int i; for (i = 0; i < 2; i++) { P(ua / s); s = s + 1; } }
		b = 3; P(ua / b);
		f = 2i; f = f; f = -f; f = ~f; P(ua / f);
		P(ia / si); P(ca / uc); P(ua / si); P(la / si); P(ua / uc); P(ca / a); P(ia / (_Complex int)a); P(ua / (si, a));
		P(ua / -a); P(ua / ~a); P(ua / (a + a)); P(ua / (a - d)); P(ua / (a * 2)); P(ua / (x * a)); P(ua / (a * a)); P(ua / (a * a * a));
		P(ua / (a / 1)); P(ua / (a / x)); P(ua / (x ? a : d)); P(ua / (t = a)); P(ua / (a + 0)); P(ua / +a);
		P(ua / (gcr * a)); P(ua / (gc * gcr)); P(ua / (gc * gc * gc)); P(ua / (a * gc)); P(ua / (a * si)); P(ua / (a * (_Complex unsigned)si));
		P(ua / (1 ? a : b)); P(ua / (0 ? b : a)); P(ua / (a + (1 - 1))); P(ua / (a * (2 - 1))); P(ua / (a - 0)); P(ua / (0 - a)); P(ua / (0 + a));
		P(ua / (1 * a)); P(ua / (a * (1 + 0i))); P(ua / (a + (0 + 0i))); P(ua / (a / (1 + 0i))); P(ua / (a + sizeof(char) - 1)); P(ua / (a * E1));
		P(ua / (a + 1 - 1)); P(ua / (1 + a - 1)); P(ua / (a * 2 / 2)); P(ua / - -a); P(ua / ((a))); P(ua / (a * 1u)); P(ua / (a * 1L));
		{
			_Complex unsigned p1 = 3, p2 = 3, p3 = 2i, p4 = 2i, p5 = (_Complex unsigned)2.0i, p6 = -2i, p7 = 3, p8 = 2i, p9 = 2i;
			_Complex long long lw = 2i;
			_Complex long lv = 2i;

			__real__ p1 = 0; P(ua / p1); __imag__ p2 = 2; P(ua / p2); __real__ p3 = 0; P(ua / p3); __imag__ p4 = 0; P(ua / (p4 * a));
			P(ua / p5); P(ua / p6); P(ia / (_Complex int)p6);
			P(ua / (p7 = a)); P(ua / (p8 *= 3)); P(ua / (p8 += a)); P(ua / p9++); P(ua / --p9);
			P(la / lw); P(la / lv); P(la / (lv * lw)); P(la / (lv * 3)); P(la / (3L * lv)); P(la / (lv * 3LL)); P(la / 3lli); P(la / (lv * 1LL));
		}
		{ _Complex unsigned z = ua; z /= 2i; P(z); z = ua; z /= a; P(z); z = ua; z /= b; P(z); }
		{ _Complex int z = ia; z /= si; P(z); z = ia; z /= -1; P(z); }
	}
	return 0;
}

const _Complex unsigned ext = 2i;
