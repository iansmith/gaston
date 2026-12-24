/* The library that builtins.c calls: every function says which one it is and
   returns something made of its arguments, so that the program shows which
   function a builtin calls, with which arguments, and what it does with the
   result. atan2 is here because gcc computes __builtin_carg with it. */
void puts_(const char *s);
void nl(void);

#define NAME(n) (puts_(n), nl())

#define UNARY(fn, T, k) \
T _Complex fn(T _Complex z) \
{ \
	NAME(#fn); \
	return __builtin_complex((T)(__real__ z + k), (T)(__imag__ z * 2)); \
}
#define FAMILY(fn, k) UNARY(fn, double, k) UNARY(fn##f, float, k) UNARY(fn##l, long double, k)

FAMILY(cacos, 1) FAMILY(cacosh, 2) FAMILY(casin, 3) FAMILY(casinh, 4) FAMILY(catan, 5) FAMILY(catanh, 6)
FAMILY(ccos, 7) FAMILY(ccosh, 8) FAMILY(cexp, 9) FAMILY(clog, 10) FAMILY(cproj, 12)
FAMILY(csin, 13) FAMILY(csinh, 14) FAMILY(csqrt, 15) FAMILY(ctan, 16) FAMILY(ctanh, 17)

#define ABS(fn, T) T fn(T _Complex z) { NAME(#fn); return __real__ z * 100 + __imag__ z; }
ABS(cabs, double) ABS(cabsf, float) ABS(cabsl, long double)

#define POW(fn, T) \
T _Complex fn(T _Complex z, T _Complex w) \
{ \
	NAME(#fn); \
	return __builtin_complex((T)(__real__ z + 10 * __real__ w), (T)(__imag__ z + 10 * __imag__ w)); \
}
POW(cpow, double) POW(cpowf, float) POW(cpowl, long double)

#define ATAN2(fn, T) T fn(T y, T x) { NAME(#fn); return y * 1000 + x; }
ATAN2(atan2, double) ATAN2(atan2f, float) ATAN2(atan2l, long double)

/* A program that has these calls conj, creal, cimag or carg: no builtin does. */
#define TRAP(fn, R, T) R fn(T _Complex z) { NAME(#fn " called"); return 0; }
TRAP(conj, double _Complex, double) TRAP(conjf, float _Complex, float) TRAP(conjl, long double _Complex, long double)
TRAP(creal, double, double) TRAP(crealf, float, float) TRAP(creall, long double, long double)
TRAP(cimag, double, double) TRAP(cimagf, float, float) TRAP(cimagl, long double, long double)
TRAP(carg, double, double) TRAP(cargf, float, float) TRAP(cargl, long double, long double)
