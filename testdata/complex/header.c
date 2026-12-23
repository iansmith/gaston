/* <complex.h> with the default runtime, whose C library has no complex
   functions: the header gives what belongs to the compiler, the macros
   complex, _Complex_I, I, CMPLX, CMPLXF and CMPLXL, and the arithmetic needs
   no library. */
#include <complex.h>

void putl(long v);
void putx(unsigned long v);
void putd(double d);
void putf(float f);
void puts_(const char *s);
void nl(void);

#define PD(z) (putd(__real__(z)), putd(__imag__(z)), nl())
#define PF(z) (putf(__real__(z)), putf(__imag__(z)), nl())
#define TYPE(e) _Generic((e), float: 1, double: 2, long double: 3, \
	float complex: 4, double complex: 5, long double complex: 6, default: 0)

static const double complex sd = CMPLX(1.5, -2.5);
static float complex sf = CMPLXF(-0.0f, 3.0f);
static long double complex sl = CMPLXL(4.0L, -0.0L);
static double complex si = 2.0 * I;
static double complex table[2] = { CMPLX(-0.0, 0.0), I };

int main(void)
{
	double complex z = 1.0 + 2.0 * I;
	float complex f = 3.0f - I;
	double inf = __builtin_inf();
	volatile double one = 1.0, zero = 0.0;

	puts_("types"); nl();
	putl(TYPE(I)); putl(TYPE(_Complex_I)); putl(TYPE(2.0 * I)); putl(TYPE(2.0f * I)); putl(TYPE(2.0L * I));
	putl(TYPE(CMPLX(1, 2))); putl(TYPE(CMPLXF(1, 2))); putl(TYPE(CMPLXL(1, 2)));
	putl(TYPE(CMPLX(1.0f, 2.0L))); putl(TYPE(CMPLXF(1.0, 2.0L))); putl(TYPE(f)); putl(TYPE(z + f));
	putl(sizeof(I)); putl(sizeof(CMPLX(1, 2))); putl(sizeof(CMPLXF(1, 2))); putl(sizeof(CMPLXL(1, 2)));

	puts_("values"); nl();
	PD(z); PF(f); PD(sd); PF(sf); PD(sl); PD(si); PD(table[0]); PD(table[1]);
	PF(I); PD(I * I); PD(z * z); PD(z / CMPLX(0.0, 1.0)); PD(z * I); PD(z / I); PD(~z);
	PD(CMPLX(one, zero)); PF(CMPLXF(one, 2)); PD(CMPLXL(zero, one));

	/* CMPLX makes the value that the sum of the parts does not: the product
	   with I has a real part too. */
	puts_("cmplx"); nl();
	PD(CMPLX(0.0, inf)); PD(0.0 + inf * I);
	PD(CMPLX(one, -0.0)); PD(one - 0.0 * I);
	PD(CMPLX(-0.0, -0.0)); PD(-0.0 - 0.0 * I);
	PD(CMPLX(inf, -inf)); PD(inf - inf * I);
	return 0;
}
