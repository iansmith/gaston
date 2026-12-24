/* The built-in <tgmath.h> of the default runtime: which function each macro
   calls for each type of argument, and the type of the result, as gcc's
   program has them with glibc's <tgmath.h> (__builtin_tgmath). The functions
   are defined here, so the program needs no library; each records its
   number: 1 for the double one, 2 float, 3 long double, 4 to 6 for the
   complex ones. */
#include <math.h>
#include <complex.h>

long write(int fd, const void *buf, unsigned long n);

static int sel;

#define R1(n) \
	double n(double x) { sel = 1; return 0; } \
	float n##f(float x) { sel = 2; return 0; } \
	long double n##l(long double x) { sel = 3; return 0; }
#define C1(n) \
	double complex c##n(double complex x) { sel = 4; return 0; } \
	float complex c##n##f(float complex x) { sel = 5; return 0; } \
	long double complex c##n##l(long double complex x) { sel = 6; return 0; }
#define CR1(n) \
	double (c##n)(double complex x) { sel = 4; return 0; } \
	float (c##n##f)(float complex x) { sel = 5; return 0; } \
	long double (c##n##l)(long double complex x) { sel = 6; return 0; }
#define R2(n) \
	double n(double x, double y) { sel = 1; return 0; } \
	float n##f(float x, float y) { sel = 2; return 0; } \
	long double n##l(long double x, long double y) { sel = 3; return 0; }
#define RI(n, t) \
	t n(double x) { sel = 1; return 0; } \
	t n##f(float x) { sel = 2; return 0; } \
	t n##l(long double x) { sel = 3; return 0; }
#define RX(n, t) \
	double n(double x, t y) { sel = 1; return 0; } \
	float n##f(float x, t y) { sel = 2; return 0; } \
	long double n##l(long double x, t y) { sel = 3; return 0; }

R1(acos) C1(acos) R1(acosh) C1(acosh) R1(asin) C1(asin) R1(asinh) C1(asinh)
R1(atan) C1(atan) R1(atanh) C1(atanh) R1(cos) C1(cos) R1(cosh) C1(cosh)
R1(exp) C1(exp) R1(log) C1(log) R1(sin) C1(sin) R1(sinh) C1(sinh)
R1(sqrt) C1(sqrt) R1(tan) C1(tan) R1(tanh) C1(tanh)
R1(fabs) CR1(abs) R2(pow)
double complex cpow(double complex x, double complex y) { sel = 4; return 0; }
float complex cpowf(float complex x, float complex y) { sel = 5; return 0; }
long double complex cpowl(long double complex x, long double complex y) { sel = 6; return 0; }
CR1(arg) CR1(imag) CR1(real) C1(proj)
double complex conj(double complex x) { sel = 4; return 0; }
float complex conjf(float complex x) { sel = 5; return 0; }
long double complex conjl(long double complex x) { sel = 6; return 0; }
R2(atan2) R1(cbrt) R1(ceil) R2(copysign) R1(erf) R1(erfc) R1(exp2) R1(expm1) R2(fdim) R1(floor)
double fma(double x, double y, double z) { sel = 1; return 0; }
float fmaf(float x, float y, float z) { sel = 2; return 0; }
long double fmal(long double x, long double y, long double z) { sel = 3; return 0; }
R2(fmax) R2(fmin) R2(fmod) RX(frexp, int *) R2(hypot) RI(ilogb, int) RX(ldexp, int) R1(lgamma)
RI(llrint, long long) RI(llround, long long) R1(log10) R1(log1p) R1(log2) R1(logb)
RI(lrint, long) RI(lround, long) R1(nearbyint) R2(nextafter) RX(nexttoward, long double)
R2(remainder) R1(rint) R1(round) RX(scalbln, long) RX(scalbn, int) R1(tgamma) R1(trunc)
double remquo(double x, double y, int *q) { sel = 1; return 0; }
float remquof(float x, float y, int *q) { sel = 2; return 0; }
long double remquol(long double x, long double y, int *q) { sel = 3; return 0; }

/* The functions are defined; from here on their names are the macros. */
#include <tgmath.h>

static void putl(long v)
{
	char buf[24];
	int i = 23;

	buf[i] = '\n';
	do {
		i = i - 1;
		buf[i] = '0' + v % 10;
		v = v / 10;
	} while (v != 0);
	write(1, buf + i, 24 - i);
}

static void name(const char *s)
{
	unsigned long n = 0;

	while (s[n]) n = n + 1;
	write(1, s, n);
	write(1, " ", 1);
}

/* The type of the result: 1 float, 2 double, 3 long double, 4 to 6 the
   complex types, 7 int, 8 long, 9 long long. */
#define TYPE(e) _Generic((e), float: 1, double: 2, long double: 3, \
	float complex: 4, double complex: 5, long double complex: 6, \
	int: 7, long: 8, long long: 9, default: 0)
/* The function called, then the type. The result is used: glibc declares
   fabs, ceil and others const, and gcc drops a call of those otherwise. */
static volatile int sink;
#define T(e) (sel = 0, sink = (e) != 0, sum = sum * 100 + sel * 10 + TYPE(e))
#define END(s) (name(s), putl(sum), sum = 0)

/* Every type of argument. */
#define EACH(f) (T(f(c)), T(f(i)), T(f(u)), T(f(l)), T(f(x)), T(f(d)), T(f(fc)), T(f(dc)), END(#f), \
	T(f(ld)), T(f(ldc)), T(f(ci)), T(f(b)), T(f(e)), T(f(cx)), T(f(vd)), T(f(bf.w)), END(#f))
/* A function of real arguments only. */
#define REAL(f) (T(f(c)), T(f(i)), T(f(l)), T(f(x)), T(f(d)), T(f(ld)), T(f(cx)), T(f(b)), END(#f))
#define REAL2(f) (T(f(x, x)), T(f(x, d)), T(f(d, x)), T(f(i, x)), T(f(x, i)), T(f(i, i)), T(f(l, d)), T(f(c, c)), END(#f), \
	T(f(ld, x)), T(f(x, ld)), T(f(ld, d)), T(f(i, ld)), T(f(ld, ld)), T(f(cx, vd)), T(f(e, x)), END(#f))
#define WITH(f, a) (T(f(c, a)), T(f(i, a)), T(f(x, a)), T(f(d, a)), T(f(ld, a)), END(#f))

int main(void)
{
	unsigned char c = 1;
	int i = 2, q;
	unsigned u = 3;
	long l = 4;
	float x = 5;
	double d = 6;
	float complex fc = 7;
	double complex dc = 8;
	long double ld = 9;
	long double complex ldc = 10;
	_Complex int ci = 11;
	_Bool b = 1;
	enum { E } e = E;
	const float cx = 12;
	volatile double vd = 13;
	struct { unsigned w : 5; } bf = { 14 };
	long sum = 0;

	EACH(acos); EACH(acosh); EACH(asin); EACH(asinh); EACH(atan); EACH(atanh);
	EACH(cos); EACH(cosh); EACH(exp); EACH(log); EACH(sin); EACH(sinh);
	EACH(sqrt); EACH(tan); EACH(tanh); EACH(fabs);
	EACH(carg); EACH(cimag); EACH(creal); EACH(conj); EACH(cproj);

	REAL2(pow);
	T(pow(x, fc)); T(pow(fc, x)); T(pow(d, fc)); T(pow(fc, d)); T(pow(i, fc)); T(pow(fc, i));
	T(pow(dc, x)); T(pow(x, dc)); END("pow");
	T(pow(fc, fc)); T(pow(dc, dc)); T(pow(fc, dc)); T(pow(i, dc)); T(pow(2.0, 0.5 + 0 * I));
	T(pow(2.0f, 1.0fi)); T(pow(2, 1.0fi)); T(pow(1.0fi, 1.0)); END("pow");
	T(pow(ld, x)); T(pow(x, ld)); T(pow(ldc, x)); T(pow(fc, ld)); T(pow(ld, dc)); T(pow(ci, x));
	T(pow(x, ci)); T(pow(ci, ld)); END("pow");

	REAL(cbrt); REAL(ceil); REAL(erf); REAL(erfc); REAL(exp2); REAL(expm1); REAL(floor);
	REAL(ilogb); REAL(lgamma); REAL(llrint); REAL(llround); REAL(log10); REAL(log1p);
	REAL(log2); REAL(logb); REAL(lrint); REAL(lround); REAL(nearbyint); REAL(rint);
	REAL(round); REAL(tgamma); REAL(trunc);
	REAL2(atan2); REAL2(copysign); REAL2(fdim); REAL2(fmax); REAL2(fmin); REAL2(fmod);
	REAL2(hypot); REAL2(nextafter); REAL2(remainder);
	WITH(frexp, &q); WITH(ldexp, i); WITH(scalbn, i); WITH(scalbln, l); WITH(nexttoward, d); WITH(nexttoward, ld);
	T(fma(x, x, x)); T(fma(x, x, d)); T(fma(x, d, x)); T(fma(d, x, x)); T(fma(i, x, x));
	T(fma(x, x, i)); T(fma(i, i, i)); T(fma(c, x, l)); END("fma");
	T(fma(ld, x, x)); T(fma(x, ld, x)); T(fma(x, x, ld)); T(fma(i, d, ld)); T(fma(cx, cx, cx)); END("fma");
	T(remquo(x, x, &q)); T(remquo(x, d, &q)); T(remquo(d, x, &q)); T(remquo(i, x, &q));
	T(remquo(x, i, &q)); T(remquo(i, i, &q)); T(remquo(ld, x, &q)); T(remquo(x, ld, &q)); END("remquo");

	/* The argument is evaluated once. */
	q = 0;
	(void)cos((q = q + 1, x));
	(void)pow((q = q + 1, i), (q = q + 1, fc));
	putl(q);
	return 0;
}
