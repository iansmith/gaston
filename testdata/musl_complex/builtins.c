/* The complex builtins without <complex.h>, with musl's functions behind
   them: a program that never names cexp gets musl's cexp. The long double
   forms are left to testdata/complex/builtins.c: the reference computes them
   in binary128. */
#include <stdio.h>

static unsigned long long dbits(double d) { union { double d; unsigned long long u; } v; v.d = d; return v.u; }
static unsigned fbits(float f) { union { float f; unsigned u; } v; v.f = f; return v.u; }

#define D(e) (zd = (e), printf("%-36s %016llx %016llx\n", #e, dbits(__real__ zd), dbits(__imag__ zd)))
#define F(e) (zf = (e), printf("%-36s %08x %08x\n", #e, fbits(__real__ zf), fbits(__imag__ zf)))
#define R(e) printf("%-36s %016llx\n", #e, dbits(e))

volatile double _Complex a = 0.75 - 1.25i, b = -2.5 + 0.5i;
volatile float _Complex af = 0.75f - 1.25fi;

int main(void)
{
	double _Complex zd;
	float _Complex zf;

	R(__builtin_cabs(a)); R(__builtin_cabsf(af)); R(__builtin_carg(a)); R(__builtin_cargf(af));
	R(__builtin_creal(a)); R(__builtin_cimag(a)); D(__builtin_conj(a));
	D(__builtin_cacos(a)); D(__builtin_cacosh(a)); D(__builtin_casin(a)); D(__builtin_casinh(a)); D(__builtin_catan(a)); D(__builtin_catanh(a));
	D(__builtin_ccos(a)); D(__builtin_ccosh(a)); D(__builtin_cexp(a)); D(__builtin_clog(a)); D(__builtin_cproj(a));
	D(__builtin_csin(a)); D(__builtin_csinh(a)); D(__builtin_csqrt(a)); D(__builtin_ctan(a)); D(__builtin_ctanh(a)); D(__builtin_cpow(a, b));
	F(__builtin_cacosf(af)); F(__builtin_cexpf(af)); F(__builtin_clogf(af)); F(__builtin_csqrtf(af)); F(__builtin_cpowf(af, af)); F(__builtin_cprojf(af));
	D(__builtin_cexp(__builtin_clog(b))); D(__builtin_csqrt(__builtin_conj(b)) * __builtin_cabs(b));
	return 0;
}
