/* <fenv.h>: exception flags, rounding modes and the environment, as gcc. */
#include <fenv.h>

extern int printf(const char *fmt, ...);

static unsigned long bits(double d) {
    union { double d; unsigned long u; } v;
    v.d = d;
    return v.u;
}

static unsigned bitsf(float f) {
    union { float f; unsigned u; } v;
    v.f = f;
    return v.u;
}

static void flags(const char *what) {
    printf("%s: %d\n", what, fetestexcept(FE_ALL_EXCEPT));
    feclearexcept(FE_ALL_EXCEPT);
}

int main(void) {
    static const int modes[] = { FE_TONEAREST, FE_UPWARD, FE_DOWNWARD, FE_TOWARDZERO };
    volatile double one = 1, three = 3, zero = 0, huge = 1e308, tiny = 1e-308, r;
    volatile float onef = 1, threef = 3, rf;
    fenv_t env;
    fexcept_t saved;
    int i;

    printf("%d %d %d %d %d %d\n", FE_INVALID, FE_DIVBYZERO, FE_OVERFLOW,
           FE_UNDERFLOW, FE_INEXACT, FE_ALL_EXCEPT);
    printf("%d %d %d %d\n", FE_TONEAREST, FE_UPWARD, FE_DOWNWARD, FE_TOWARDZERO);

    feclearexcept(FE_ALL_EXCEPT);
    r = one + one;
    flags("exact");
    r = one / three;
    flags("inexact");
    r = one / zero;
    flags("divbyzero");
    r = zero / zero;
    flags("invalid");
    r = huge * huge;
    flags("overflow");
    r = tiny * tiny;
    flags("underflow");

    for (i = 0; i < 4; i++) {
        double a, b;
        float f;
        if (fesetround(modes[i]) != 0) return 1;
        r = one / three;
        a = r;
        r = -one / three;
        b = r;
        rf = onef / threef;
        f = rf;
        printf("%d %lx %lx %x\n", fegetround(), bits(a), bits(b), bitsf(f));
    }
    printf("%d %d\n", fesetround(5) != 0, fegetround());
    fesetround(FE_TONEAREST);
    feclearexcept(FE_ALL_EXCEPT);

    feraiseexcept(FE_OVERFLOW | FE_INVALID);
    printf("%d\n", fetestexcept(FE_OVERFLOW));
    fegetexceptflag(&saved, FE_ALL_EXCEPT);
    feclearexcept(FE_ALL_EXCEPT);
    fesetexceptflag(&saved, FE_INVALID);
    flags("restored");

    feraiseexcept(FE_INEXACT);
    fesetround(FE_UPWARD);
    if (fegetenv(&env) != 0) return 2;
    if (fesetenv(FE_DFL_ENV) != 0) return 3;
    printf("%d %d\n", fegetround(), fetestexcept(FE_ALL_EXCEPT));
    fesetenv(&env);
    printf("%d %d\n", fegetround(), fetestexcept(FE_ALL_EXCEPT));

    if (feholdexcept(&env) != 0) return 4;
    flags("held");
    fesetround(FE_DOWNWARD);
    feraiseexcept(FE_DIVBYZERO);
    feupdateenv(&env);
    printf("%d %d\n", fegetround(), fetestexcept(FE_ALL_EXCEPT));
    return 0;
}
