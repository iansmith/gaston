/* _Atomic complex objects with integer parts, of the sizes that need no
   lock: their compound assignments, with the divisors that gcc knows to have
   no real part, and they as operands. */
void putl(long v); void puts_(const char *s); void nl(void); void putd(double d);
#define P(z) (putl(__real__(z)), putl(__imag__(z)), nl())
#define PD(z) (putd(__real__(z)), putd(__imag__(z)), nl())
_Atomic _Complex int ga = 7 + 9i;
_Complex long long gl = -5 + 3i;
_Atomic _Complex unsigned char gc = 200 + 100i;
_Complex float gd = 1.5 - 2.5i;
_Atomic int gi = 100;
int main(void)
{
	_Atomic _Complex int a = 7 + 9i, im = 3i, re = 2;
	_Complex int p = 4 + 5i, q = 3i;
	_Atomic _Complex short s = 300 - 200i;
	P(a); P(ga); P(gl); P(gc);
	a += p; P(a); a -= 2i; P(a); a *= p; P(a); a /= p; P(a); a /= q; P(a); a /= 3i; P(a); a /= im; P(a); a /= re; P(a);
	a = 100 + 50i; a /= (_Complex int)3i; P(a); a = 100 + 50i; P(a / im); P(a / re); P(a / ga); P(p / im); P(p * im);
	ga *= ga; P(ga); ga /= 2i; P(ga); ga /= im; P(ga); ga++; P(ga); --ga; P(ga); P(ga++); P(ga--); P(-ga); P(~ga);
	gl *= p; P(gl); gl /= a; P(gl); gl += 1.5; P(gl); gl -= gd; P(gl); gl /= 2.0i; P(gl);
	gc += 100; P(gc); gc *= 3i; P(gc); gc /= 7; P(gc); gc /= 2i; P(gc);
	s *= s; P(s); s /= 3; P(s); s /= gc; P(s); s += gi; P(s);
	gi += a; putl(gi); nl(); gi *= 2i; putl(gi); nl(); gi = 100; gi /= im; putl(gi); nl(); gi = 100; gi /= (2 + 2i); putl(gi); nl();
	gd *= a; PD(gd); gd /= im; PD(gd); gd += gl; PD(gd); gd /= 2i; PD(gd);
	{ double d = 10; d /= im; putd(d); d = 10; d *= ga; putd(d); nl(); }
	return 0;
}
