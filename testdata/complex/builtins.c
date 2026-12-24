/* The complex builtins that gcc has without <complex.h>, as it compiles them
   at -O0: conj, creal and cimag are operations, carg is atan2 of the parts,
   and every other one calls the library function of its name, which here is
   one of builtins_lib.c. The arguments are converted as a prototype would
   convert them, and the result has the type of the function. */
void putl(long v);
void putd(double d);
void puts_(const char *s);
void nl(void);

#define TYPE(e) _Generic((e), float: 1, double: 2, long double: 3, \
	_Complex float: 4, _Complex double: 5, _Complex long double: 6, default: 0)
/* The type of a call, its size, and its value. */
#define R(e) (puts_(#e), puts_(" "), putl(TYPE(e) * 100 + sizeof(e)), putd(e), nl())
#define C(e) (puts_(#e), puts_(" "), putl(TYPE(e) * 100 + sizeof(e)), z_ = (e), putd(__real__ z_), putd(__imag__ z_), nl())

volatile float _Complex zf = 1.5f + 2.5fi;
volatile double _Complex zd = 3.5 - 4.5i;
volatile long double _Complex zl = -5.5L + 6.5Li;
volatile _Complex int zi = 7 - 8i;
volatile double d = 9.25;
volatile float f = 2.5f;
volatile int i = -3;
volatile long double ld = 1.75L;
static int calls;
static double _Complex next(void) { calls++; return zd + calls; }

static double sr = __builtin_creal(1.5 + 2.5i);
static float si = __builtin_cimagf(1.5 + 2.5i);
static double _Complex sc = __builtin_conj(1.5 + 2.5i);
static long double _Complex scl = __builtin_conjl(1.5f - 2.5fi);
static double sn = __builtin_creal(7) + __builtin_cimag(7);

int main(void)
{
	long double _Complex z_;

	puts_("conj, creal, cimag"); nl();
	C(__builtin_conj(zd)); C(__builtin_conjf(zf)); C(__builtin_conjl(zl));
	C(__builtin_conj(zf)); C(__builtin_conjf(zd)); C(__builtin_conjl(zf)); C(__builtin_conj(zl));
	C(__builtin_conj(d)); C(__builtin_conjf(i)); C(__builtin_conjl(f)); C(__builtin_conj(zi)); C(__builtin_conjf(zi));
	C(__builtin_conj(-0.0)); C(__builtin_conj(__builtin_complex(1.0, -0.0))); C(__builtin_conj(__builtin_complex(-0.0, __builtin_inf())));
	R(__builtin_creal(zd)); R(__builtin_crealf(zf)); R(__builtin_creall(zl)); R(__builtin_cimag(zd)); R(__builtin_cimagf(zf)); R(__builtin_cimagl(zl));
	R(__builtin_creal(zf)); R(__builtin_crealf(zd)); R(__builtin_creall(zd)); R(__builtin_cimag(zl)); R(__builtin_cimagf(zl)); R(__builtin_cimagl(zf));
	R(__builtin_creal(d)); R(__builtin_cimag(d)); R(__builtin_crealf(i)); R(__builtin_cimagf(i)); R(__builtin_creall(zi)); R(__builtin_cimagl(zi));
	R(__builtin_crealf(16777217.0 + 0.1i)); R(__builtin_cimagf(0.1 + 16777217.0i)); R(__builtin_creal(1.0L + 2.0Li));
	R(sr); R(si); C(sc); C(scl); R(sn);
	C(__builtin_conj(next())); R(__builtin_creal(next())); R(__builtin_cimag(next())); putl(calls);
	C(__builtin_conj(__builtin_conj(zd))); R(__builtin_creal(__builtin_conj(zd)) + __builtin_cimag(__builtin_conj(zd)));

	puts_("carg"); nl();
	R(__builtin_carg(zd)); R(__builtin_cargf(zf)); R(__builtin_cargl(zl));
	R(__builtin_carg(zf)); R(__builtin_cargf(zd)); R(__builtin_cargl(zi)); R(__builtin_carg(d)); R(__builtin_cargf(i));
	R(__builtin_carg(next())); putl(calls);

	puts_("the functions"); nl();
	R(__builtin_cabs(zd)); R(__builtin_cabsf(zf)); R(__builtin_cabsl(zl)); R(__builtin_cabs(zf)); R(__builtin_cabsf(zd)); R(__builtin_cabs(d)); R(__builtin_cabsl(i));
	C(__builtin_cacos(zd)); C(__builtin_cacosf(zf)); C(__builtin_cacosl(zl));
	C(__builtin_cacosh(zd)); C(__builtin_cacoshf(zf)); C(__builtin_cacoshl(zl));
	C(__builtin_casin(zd)); C(__builtin_casinf(zf)); C(__builtin_casinl(zl));
	C(__builtin_casinh(zd)); C(__builtin_casinhf(zf)); C(__builtin_casinhl(zl));
	C(__builtin_catan(zd)); C(__builtin_catanf(zf)); C(__builtin_catanl(zl));
	C(__builtin_catanh(zd)); C(__builtin_catanhf(zf)); C(__builtin_catanhl(zl));
	C(__builtin_ccos(zd)); C(__builtin_ccosf(zf)); C(__builtin_ccosl(zl));
	C(__builtin_ccosh(zd)); C(__builtin_ccoshf(zf)); C(__builtin_ccoshl(zl));
	C(__builtin_cexp(zd)); C(__builtin_cexpf(zf)); C(__builtin_cexpl(zl));
	C(__builtin_clog(zd)); C(__builtin_clogf(zf)); C(__builtin_clogl(zl));
	C(__builtin_cproj(zd)); C(__builtin_cprojf(zf)); C(__builtin_cprojl(zl));
	C(__builtin_csin(zd)); C(__builtin_csinf(zf)); C(__builtin_csinl(zl));
	C(__builtin_csinh(zd)); C(__builtin_csinhf(zf)); C(__builtin_csinhl(zl));
	C(__builtin_csqrt(zd)); C(__builtin_csqrtf(zf)); C(__builtin_csqrtl(zl));
	C(__builtin_ctan(zd)); C(__builtin_ctanf(zf)); C(__builtin_ctanl(zl));
	C(__builtin_ctanh(zd)); C(__builtin_ctanhf(zf)); C(__builtin_ctanhl(zl));
	C(__builtin_cpow(zd, zd)); C(__builtin_cpowf(zf, zf)); C(__builtin_cpowl(zl, zl));
	/* Arguments of other types. */
	C(__builtin_cexp(zf)); C(__builtin_cexpf(zd)); C(__builtin_cexpl(zd)); C(__builtin_cexp(d)); C(__builtin_cexpf(i)); C(__builtin_cexp(zi));
	C(__builtin_cpow(zf, i)); C(__builtin_cpowf(d, zl)); C(__builtin_cpowl(zi, ld));
	C(__builtin_cexp(__builtin_clog(zd))); C(__builtin_csqrt(__builtin_conj(zd)) + __builtin_cabs(zd));
	C(__builtin_cexp(next())); putl(calls);
	return 0;
}
