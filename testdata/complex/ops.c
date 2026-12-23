/* The parts of a complex value, conversions and the operators, on values the
   arithmetic is exact for. arith.c has the table of the others. */
void putl(long v);
void putx(unsigned long v);
void putd(double d);
void putf(float f);
void puts_(const char *s);
void nl(void);

#define PD(z) (putd(__real__(z)), putd(__imag__(z)), nl())
#define PF(z) (putf(__real__(z)), putf(__imag__(z)), nl())

typedef double _Complex CD;
typedef float _Complex CF;
typedef long double _Complex CL;

static CD id(CD z) { return z; }
static CF idf(CF z) { return z; }
static CL idl(CL z) { return z; }
static double re(CD z) { return z; }        /* the imaginary part is dropped */
static CD cx(double x) { return x; }        /* and is +0 here */
static CF narrow(CD z) { return z; }
static CD widen(CF z) { return z; }
static _Bool truth(CD z) { return z; }
static int count;
static CD next(void) { count = count + 1; return __builtin_complex((double)count, -(double)count); }

struct P { CD z; CF f; };

int main(void)
{
	CD z = 1.0, w;
	CF f;
	CL l;
	double x = 3.0;
	float xf = 2.0f;
	int i;
	_Bool b;
	double *dp;
	float *fp;
	struct P s, *sp = &s;

	puts_("parts\n");
	PD(z);
	__real__ x = 5.0;
	putd(x); putd(__imag__ x); putd(__real__ 7.5); putf(__imag__ 2.0f); nl();
	z = __builtin_complex(1.0, -0.0);
	PD(z); PD(~z); PD(-z); PD(+z);
	__imag__ z = 7.0;
	__real__ z += 1.5;
	__imag__ z *= 2.0;
	PD(z);
	dp = &__imag__ z;
	*dp = 9.0;
	dp = &__real__ z;
	dp[1] = dp[1] + 1.0;
	PD(z);
	f = 3.0f - 4.0fi;
	fp = &__real__ f;
	fp[0] = fp[1];
	PF(f);
	s.z = 2.0 + 3.0i;
	sp->f = __builtin_complex(-1.0f, 0.5f);
	__real__ s.z = __imag__ sp->f;
	__imag__ sp->z = __real__ s.f;
	PD(s.z); PF(sp->f);
	putd(__real__ next()); putd(__imag__ next()); putl(count);
	PD((CD){4.0}); PD(((CD[2]){1.0, 2.0i})[1]);

	puts_("conversions\n");
	z = 2.5 - 1.5i;
	f = z; PF(f);
	l = f; PD(l);
	z = l; PD(z);
	z = 3; PD(z);
	z = xf; PD(z);
	z = 'a'; PD(z);
	f = 1.0e300 + 1.0e-300i; PF(f);
	x = z; putd(x);
	x = f; putd(x);
	xf = (float)(8.25 + 3.0i); putf(xf);
	i = 3.75 + 9.0i; putl(i);
	i = (int)(-3.75f - 9.0fi); putl(i);
	b = 0.0 + 0.0i; putl(b);
	b = 0.0 + 1.0e-300i; putl(b);
	b = 0.5 + 0.0i; putl(b);
	b = __builtin_complex(0.0, __builtin_nan("")); putl(b);
	putl(truth(0.0) * 100 + truth(2.0i) * 10 + truth(-0.0));
	PD(id(2.0)); PF(idf(7)); PD(idl(1.25f)); putd(re(4.0 + 5.0i)); nl();
	PD(cx(-0.0)); PF(narrow(1.0e300 - 2.0i)); PD(widen(0.1f + 0.2fi));
	PD((CD)(CF)(0.1 + 0.2i)); PD((CL)1 + (CF)2.0i); PF((CF)(1.0L - 1.0iL));
	(void)z;

	puts_("operators\n");
	z = 1.0 + 2.0i;
	w = 3.0 - 1.0i;
	PD(z + w); PD(z - w); PD(z * w); PD(z / (1.0 - 1.0i));
	PD(z + 1); PD(1 + z); PD(z - 1); PD(1 - z); PD(z * 2); PD(2 * z); PD(z / 2); PD(2 / (1.0 + 1.0i));
	PD(-0.0 + __builtin_complex(-0.0, -0.0)); PD(__builtin_complex(-0.0, -0.0) - 0.0);
	PD(-1.0 * __builtin_complex(0.0, 0.0)); PD(__builtin_complex(0.0, -0.0) / -2.0);
	f = 1.0f + 2.0fi;
	PF(f + f); PF(f * f); PF(f / f); PF(f - 1.0f); PD(f + 1.0); PD(f * z); PD(z / f);
	l = 4.0L + 2.0iL;
	PD(l + l); PD(l * l); PD(l / l); PD(l * f); PD(z - l); PD(l / 2);
	putl((z == z) * 1000 + (z != z) * 100 + (z == w) * 10 + (z != w));
	putl((z == 1.0) * 1000 + (cx(1.0) == 1) * 100 + (1.0f != cx(1.0)) * 10 + (f == z));
	putl((2.0i == 2.0fi) * 10 + (__builtin_complex(__builtin_nan(""), 0.0) != __builtin_complex(__builtin_nan(""), 0.0)));
	putl(!z * 100 + !cx(0.0) * 10 + !(0.0 + 1.0i));
	putl((z && 1) * 1000 + (cx(0.0) || 0) * 100 + (z ? 1 : 2) * 10 + (cx(0.0) ? 1 : 2));
	i = 0;
	if (z) i = i + 1;
	while (cx((double)i) != 4.0) i = i + 1;
	for (w = 0; w != 3.0 + 3.0i; w += 1.0 + 1.0i) i = i + 10;
	do i = i + 100; while (!w);
	putl(i);
	PD(i ? z : w); PD(i ? z : 1); PD(!i ? 2.0f : z); PF(i ? f : 1);

	puts_("assignments\n");
	w = z;
	w += z; PD(w);
	w -= 1; PD(w);
	w *= 2.0i; PD(w);
	w /= 1.0 - 1.0i; PD(w);
	w *= f; PD(w);
	w /= 4; PD(w);
	f += z; PF(f);
	f *= 2; PF(f);
	x = 10.0;
	x += 1.0 + 5.0i; putd(x);
	x *= 2.0i; putd(x);
	i = 7;
	i -= 2.5 + 1.0i; putl(i);
	w = 1.0 + 1.0i;
	PD(w++); PD(w); PD(++w); PD(w--); PD(--w);
	f = 0.5f - 0.5fi;
	PF(f++); PF(--f);
	PD(w = f = 2); PD((w = z, w + 1));
	return 0;
}
