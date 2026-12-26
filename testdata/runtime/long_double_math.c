/* The long double functions of <math.h>: one link with several of them and of
 * their double forms, frexpl and the nexttoward family.  Only what a long
 * double of any precision prints alike. */
#define _GNU_SOURCE 1
#include <math.h>
#include <stdio.h>

int main(void) {
    volatile long double x = 0.5L;
    volatile double d = 0.5;
    printf("%.10Lg %.10Lg %.10Lg %.10Lg\n", sinl(x), cosl(x), acosl(x), powl(x, 3.0L));
    printf("%.10g %.10g %.10g %.10g\n", sin(d), cos(d), acos(d), pow(d, 3.0));
    printf("%.10Lg %.10Lg %.10Lg %.10Lg\n", sqrtl(2.0L), expl(x), logl(2.0L), fabsl(-x));
    printf("%.10Lg %.10Lg %.10Lg %.10Lg\n", exp10l(x), copysignl(x, -1.0L), scalbnl(x, 4), ldexpl(x, 3));
    int e;
    long double m = frexpl(48.0L, &e);
    printf("frexpl %Lg %d\n", m, e);
    long double whole;
    long double part = modfl(2.75L, &whole);
    printf("modfl %Lg %Lg\n", part, whole);
    printf("nexttoward %d %d %d\n", nexttoward(d, 1.0L) > d, nexttoward(d, 0.0L) < d, nexttoward(d, 0.5L) == d);
    float f = 1.0f;
    printf("nexttowardf %.9g %.9g %.9g\n", (double)nexttowardf(f, 2.0L), (double)nexttowardf(f, 0.0L),
           (double)nexttowardf(f, 1.0L));
    printf("nexttowardf %.9g %.9g %d\n", (double)nexttowardf(-f, 0.0L), (double)nexttowardf(-f, -2.0L),
           nexttowardf(0.0f, -1.0L) < 0);
    printf("nexttowardl %d %d\n", nexttowardl(x, 1.0L) > x, nextafterl(x, 0.0L) < x);
    printf("classify %d %d %d\n", isnan(x), isinf(x * 2), !!signbit(-x));
    return 0;
}
