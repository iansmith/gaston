
/* gaston built-in <tgmath.h>. Each macro calls the function that C11 7.25
   names for the types of its arguments, as gcc's does with glibc's header:
   the long double one if an argument that counts is long double, the double
   one if one is double or of an integer type, else the float one, and the
   complex one if one is complex. The result has the type of that function.
   An argument is evaluated once: _Generic does not evaluate what it selects
   by. */
#ifndef _TGMATH_H
#define _TGMATH_H
#include <math.h>
#include <complex.h>

/* A value of the type that x stands for: its own if it is a floating one,
   double or double _Complex if it is an integer one. */
#define __tg_type(x) _Generic((x), float: 0.0f, long double: 0.0L, \
	float _Complex: 0.0fi, long double _Complex: 0.0Li, default: (x) + 0.0)
/* What a macro of real functions only selects for a complex argument: the
   call is an error that names it. */
void __tgmath_real_function_with_complex_argument(void);
#define __tg_real(t, fn) _Generic((t), float: fn##f, double: fn, long double: fn##l, \
	default: __tgmath_real_function_with_complex_argument)
#define __tg_cplx(t, fn) _Generic((t), float: fn##f, double: fn, long double: fn##l, \
	float _Complex: fn##f, double _Complex: fn, long double _Complex: fn##l)
#define __tg_both(t, fn, cfn) _Generic((t), float: fn##f, double: fn, long double: fn##l, \
	float _Complex: cfn##f, double _Complex: cfn, long double _Complex: cfn##l)
#define __tg_1(x)       __tg_type(x)
#define __tg_2(x, y)    (__tg_type(x) + __tg_type(y))
#define __tg_3(x, y, z) (__tg_type(x) + __tg_type(y) + __tg_type(z))
#define acos(x) __tg_both(__tg_1(x), acos, cacos)(x)
#define asin(x) __tg_both(__tg_1(x), asin, casin)(x)
#define atan(x) __tg_both(__tg_1(x), atan, catan)(x)
#define acosh(x) __tg_both(__tg_1(x), acosh, cacosh)(x)
#define asinh(x) __tg_both(__tg_1(x), asinh, casinh)(x)
#define atanh(x) __tg_both(__tg_1(x), atanh, catanh)(x)
#define cos(x) __tg_both(__tg_1(x), cos, ccos)(x)
#define sin(x) __tg_both(__tg_1(x), sin, csin)(x)
#define tan(x) __tg_both(__tg_1(x), tan, ctan)(x)
#define cosh(x) __tg_both(__tg_1(x), cosh, ccosh)(x)
#define sinh(x) __tg_both(__tg_1(x), sinh, csinh)(x)
#define tanh(x) __tg_both(__tg_1(x), tanh, ctanh)(x)
#define exp(x) __tg_both(__tg_1(x), exp, cexp)(x)
#define log(x) __tg_both(__tg_1(x), log, clog)(x)
#define sqrt(x) __tg_both(__tg_1(x), sqrt, csqrt)(x)
#define fabs(x) __tg_both(__tg_1(x), fabs, cabs)(x)
#define pow(x, y) __tg_both(__tg_2(x, y), pow, cpow)(x, y)
#define carg(x) __tg_cplx(__tg_1(x), carg)(x)
#define cimag(x) __tg_cplx(__tg_1(x), cimag)(x)
#define conj(x) __tg_cplx(__tg_1(x), conj)(x)
#define cproj(x) __tg_cplx(__tg_1(x), cproj)(x)
#define creal(x) __tg_cplx(__tg_1(x), creal)(x)
#define cbrt(x) __tg_real(__tg_1(x), cbrt)(x)
#define ceil(x) __tg_real(__tg_1(x), ceil)(x)
#define erf(x) __tg_real(__tg_1(x), erf)(x)
#define erfc(x) __tg_real(__tg_1(x), erfc)(x)
#define exp2(x) __tg_real(__tg_1(x), exp2)(x)
#define expm1(x) __tg_real(__tg_1(x), expm1)(x)
#define floor(x) __tg_real(__tg_1(x), floor)(x)
#define ilogb(x) __tg_real(__tg_1(x), ilogb)(x)
#define lgamma(x) __tg_real(__tg_1(x), lgamma)(x)
#define llrint(x) __tg_real(__tg_1(x), llrint)(x)
#define llround(x) __tg_real(__tg_1(x), llround)(x)
#define log10(x) __tg_real(__tg_1(x), log10)(x)
#define log1p(x) __tg_real(__tg_1(x), log1p)(x)
#define log2(x) __tg_real(__tg_1(x), log2)(x)
#define logb(x) __tg_real(__tg_1(x), logb)(x)
#define lrint(x) __tg_real(__tg_1(x), lrint)(x)
#define lround(x) __tg_real(__tg_1(x), lround)(x)
#define nearbyint(x) __tg_real(__tg_1(x), nearbyint)(x)
#define rint(x) __tg_real(__tg_1(x), rint)(x)
#define round(x) __tg_real(__tg_1(x), round)(x)
#define tgamma(x) __tg_real(__tg_1(x), tgamma)(x)
#define trunc(x) __tg_real(__tg_1(x), trunc)(x)
#define atan2(x, y) __tg_real(__tg_2(x, y), atan2)(x, y)
#define copysign(x, y) __tg_real(__tg_2(x, y), copysign)(x, y)
#define fdim(x, y) __tg_real(__tg_2(x, y), fdim)(x, y)
#define fmax(x, y) __tg_real(__tg_2(x, y), fmax)(x, y)
#define fmin(x, y) __tg_real(__tg_2(x, y), fmin)(x, y)
#define fmod(x, y) __tg_real(__tg_2(x, y), fmod)(x, y)
#define hypot(x, y) __tg_real(__tg_2(x, y), hypot)(x, y)
#define nextafter(x, y) __tg_real(__tg_2(x, y), nextafter)(x, y)
#define remainder(x, y) __tg_real(__tg_2(x, y), remainder)(x, y)
#define frexp(x, y) __tg_real(__tg_1(x), frexp)(x, y)
#define ldexp(x, y) __tg_real(__tg_1(x), ldexp)(x, y)
#define nexttoward(x, y) __tg_real(__tg_1(x), nexttoward)(x, y)
#define scalbn(x, y) __tg_real(__tg_1(x), scalbn)(x, y)
#define scalbln(x, y) __tg_real(__tg_1(x), scalbln)(x, y)
#define fma(x, y, z) __tg_real(__tg_3(x, y, z), fma)(x, y, z)
#define remquo(x, y, q) __tg_real(__tg_2(x, y), remquo)(x, y, q)
#endif /* _TGMATH_H */
