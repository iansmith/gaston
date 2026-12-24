/* Three places where gcc 13 treats a complex object as the scalar it is.

   "__real__ z" and "__imag__ z" have the type of the part without the
   qualifiers of z: &__imag__ z of a const float _Complex is a float *.

   An initializer in braces with more than one element initializes the object
   from the first; the others are not evaluated (gcc warns "excess elements in
   scalar initializer", as for any scalar).

   The address of a part is no address constant, so a pointer to one is set
   at run time. */
void putl(long v);
void putd(double d);
void putf(float f);
void puts_(const char *s);
void nl(void);

#define PD(z) (putd(__real__(z)), putd(__imag__(z)), nl())
#define PF(z) (putf(__real__(z)), putf(__imag__(z)), nl())
#define PI(z) (putl(__real__(z)), putl(__imag__(z)), nl())
/* 1: a pointer to the plain type; 2 const, 3 volatile, 4 both. */
#define Q(p, T) _Generic((p), T *: 1, const T *: 2, volatile T *: 3, const volatile T *: 4, default: 0)

static int calls;
static int g(void) { calls++; return 7; }

const float _Complex cf = 1.5f - 2.5fi;
volatile double _Complex vd = 3.0 + 4.0i;
const volatile long double _Complex cvl = 5.0L;
const _Complex int ci = 6 + 7i;
const double _Complex ca[2] = { 1.0 + 2.0i, 3.0 - 4.0i };
struct s { const double _Complex z; int n; };
const struct s cs = { 8.0 - 9.0i, 10 };

double _Complex sz = { 1.0, 2.0 };
static float _Complex sf = { 3.0f, 4.0f, 5.0f };
_Complex int si = { 6, 7 };
double _Complex sa[2] = { { 1.0, 2.0 }, { 3.0 } };
struct s ss = { { 1.5, 2.5 }, 3 };
int sx = { 4, 5 };
double _Complex se = { };

int main(void)
{
	__typeof__(__real__ cf) tf = 0;
	__typeof__(__imag__ cvl) tl = 0;
	__typeof__(__real__ ci) ti = 0;
	double *p;
	float *q;

	puts_("qualifiers"); nl();
	putl(Q(&__real__ cf, float)); putl(Q(&__imag__ cf, float)); putl(Q(&cf, float _Complex));
	putl(Q(&__real__ vd, double)); putl(Q(&__imag__ vd, double)); putl(Q(&vd, double _Complex));
	putl(Q(&__real__ cvl, long double)); putl(Q(&__imag__ cvl, long double)); putl(Q(&cvl, long double _Complex));
	putl(Q(&__real__ ci, int)); putl(Q(&__imag__ ca[1], double)); putl(Q(&__real__ cs.z, double)); putl(Q(&cs.z, double _Complex));
	putl(Q(&__real__ *&cf, float)); putl(Q(&tf, float)); putl(Q(&tl, long double)); putl(Q(&ti, int));
	nl();
	/* The types are not const: these are assignments. */
	tf = __real__ cf; tl = __imag__ cvl; ti = __imag__ ci;
	putf(tf); putd(tl); putl(ti); nl();
	p = &__imag__ vd; *p = 40.0; __real__ vd = 30.0; PD(vd);
	q = &__real__ cf; putf(*q); putf(q[1]); nl();
	p = &__imag__ ca[1]; putd(*p); putd(p[-1]); putd(*&__real__ cs.z); nl();

	puts_("initializers"); nl();
	{
		double _Complex z = { 1.0, 2.0 };
		float _Complex f = { 3.0f, g() };
		_Complex int i = { g(), g() };
		double _Complex a[2] = { { 1.0, 2.0 }, { 3.0, g(), g() } };
		struct s s = { { 1.5, g() }, 3 };
		int x = { 4, g() };
		int *ip = { &x, 0 };
		double _Complex e = { };
		double _Complex n = { { 9.0 } };

		PD(z); PF(f); PI(i); PD(a[0]); PD(a[1]); PD(s.z); putl(s.n); putl(x); putl(*ip); nl();
		PD(e); PD(n); putl(calls); nl();
	}
	PD(sz); PF(sf); PI(si); PD(sa[0]); PD(sa[1]); PD(ss.z); putl(ss.n); putl(sx); nl(); PD(se);

	puts_("addresses"); nl();
	{
		static double _Complex z = 1.0 + 2.0i;
		double *re = &__real__ z, *im = &__imag__ z;
		static double *base = (double *)&z + 1; /* this one is constant */

		*re = 5.0; *im = 6.0; PD(z); putl(im == base); putl(re + 1 == im); putl(&__real__ z == 0); nl();
	}
	return 0;
}
