/* The complex types: spellings, sizes, alignments, layout in structs, unions
   and arrays, the types of constants and of expressions. */
void putl(long v);
void putx(unsigned long v);
void putd(double d);
void putf(float f);
void puts_(const char *s);
void nl(void);

#define PD(z) (putd(__real__(z)), putd(__imag__(z)), nl())
#define PF(z) (putf(__real__(z)), putf(__imag__(z)), nl())
/* 1 float, 2 double, 3 long double; 11, 12 and 13 their complex types. */
#define T(x) _Generic((x), float: 1, double: 2, long double: 3, \
	float _Complex: 11, double _Complex: 12, long double _Complex: 13, default: 0)

struct S1 { char c; float _Complex f; char d; };
struct S2 { char c; double _Complex d; char e; };
struct S3 { char c; long double _Complex l; char e; };
union U { double _Complex z; double a[2]; };
typedef float _Complex CF;
typedef _Complex double CD;

_Complex float s1;
float _Complex s2;
double _Complex s3;
_Complex double s4;
_Complex s5;                 /* double _Complex, a GNU extension */
__complex__ double s6;
double __complex__ s7;
const double _Complex s8 = 1.0;
double const volatile _Complex s9;
long double _Complex s10;
_Complex long double s11;
long _Complex double s12;
static CF _Alignas(16) s13;

int main(void)
{
	struct S1 v1;
	struct S2 v2;
	struct S3 v3;
	union U u;
	double _Complex a[3];
	CD *p = a;

	puts_("sizes "); putl(sizeof(float _Complex) * 10000 + sizeof(double _Complex) * 100 + sizeof(long double _Complex));
	puts_("aligns "); putl(_Alignof(float _Complex) * 10000 + _Alignof(double _Complex) * 100 + _Alignof(long double _Complex));
	puts_("structs "); putl(sizeof v1 * 10000 + sizeof v2 * 100 + sizeof v3);
	puts_("offsets "); putl(((char *)&v1.f - (char *)&v1) * 10000 + ((char *)&v2.d - (char *)&v2) * 100 + ((char *)&v3.l - (char *)&v3));
	puts_("after "); putl(((char *)&v1.d - (char *)&v1) * 10000 + ((char *)&v2.e - (char *)&v2) * 100 + ((char *)&v3.e - (char *)&v3));
	puts_("array "); putl(sizeof a * 100 + ((char *)&a[2] - (char *)a));
	puts_("spellings ");
	putl(T(s1) * 1000000 + T(s2) * 10000 + T(s3) * 100 + T(s4));
	putl(T(s5) * 1000000 + T(s6) * 10000 + T(s7) * 100 + T(s8));
	putl(T(s9) * 1000000 + T(s10) * 10000 + T(s11) * 100 + T(s12));
	putl(T(s13) * 100 + T(*p));
	puts_("constants ");
	putl(T(1.0i) * 1000000 + T(1.0fi) * 10000 + T(1.0if) * 100 + T(1.0j));
	putl(T(1.0iL) * 1000000 + T(1.0Li) * 10000 + T(2.0jf) * 100 + T(0x1p3i));
	putl(sizeof(1.0i) * 10000 + sizeof(1.0fi) * 100 + sizeof(1.0il));
	puts_("expressions ");
	putl(T(s1 + s2) * 1000000 + T(s1 + s3) * 10000 + T(s1 + 1) * 100 + T(s1 + 1.0));
	putl(T(s3 + 1.0f) * 1000000 + T(1.0L + s1) * 10000 + T(s3 * s10) * 100 + T('a' / s1));
	putl(T(-s1) * 1000000 + T(~s3) * 10000 + T(+s10) * 100 + T(1 ? s1 : s3));
	putl(T(__real__ s1) * 1000000 + T(__imag__ s3) * 10000 + T(__real__ s10) * 100 + T(__imag__ 1.0f));
	putl(T(1 ? s1 : 1.0) * 1000000 + T(1 ? 1 : s1) * 10000 + T(s1 += s3) * 100 + T((CD)1));
	putl(T(__builtin_complex(1.0f, 2.0f)) * 10000 + T(__builtin_complex(1.0, 2.0)) * 100 + T(__builtin_complex(1.0L, 2.0L)));
	puts_("classify "); putl(__builtin_classify_type(s1) * 100 + __builtin_classify_type(s10));

	/* The real part is first. */
	u.z = __builtin_complex(1.5, -2.5);
	putd(u.a[0]); putd(u.a[1]); nl();
	u.a[0] = 8.0;
	u.a[1] = -0.0;
	PD(u.z);
	a[0] = 1.0;
	a[1] = 2.0i;
	a[2] = 3.0 + 4.0i;
	PD(a[0]); PD(a[1]); PD(a[2]); PD(*(p + 2)); PD(p[1]);
	v1.c = 1; v1.d = 2; v1.f = 3.0f - 4.0fi;
	PF(v1.f); putl(v1.c * 10 + v1.d);
	v3.c = 5; v3.e = 6; v3.l = 7.0L + 8.0iL;
	PD(v3.l); putl(v3.c * 10 + v3.e);
	PD(s8);
	return 0;
}
