/* The macros, types and declarations of the standard headers, as a program
 * compiled without -nostdinc sees gaston's built-in ones.
 * rt_headers.want is what gcc prints for this file. */
#include <assert.h>
#include <ctype.h>
#include <errno.h>
#include <float.h>
#include <inttypes.h>
#include <iso646.h>
#include <limits.h>
#include <locale.h>
#include <math.h>
#include <signal.h>
#include <stdalign.h>
#include <stdarg.h>
#include <stdatomic.h>
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>

#define P(x) printf("%s=%lld\n", #x, (long long)(x))

static int vsum(const char *fmt, ...) {
    char b[64];
    va_list ap;
    va_start(ap, fmt);
    int n = vsnprintf(b, sizeof b, fmt, ap);
    va_end(ap);
    puts(b);
    return n;
}

static void math(void) {
    volatile double v[] = {0.0, -0.0, 4.9e-324, 1.5, -2.5, INFINITY, -INFINITY, NAN, HUGE_VAL};
    for (int i = 0; i < 9; i++) {
        double x = v[i];
        printf("%d %d %d %d %d %d %d %d %d %d %d %d %d\n", i, fpclassify(x), !!isfinite(x), isinf(x),
               !!isnan(x), !!isnormal(x), !!signbit(x), isgreater(x, 1.0), isgreaterequal(x, 1.5),
               isless(x, 1.0), islessequal(x, 0.0), islessgreater(x, 1.5), isunordered(x, 1.0));
    }
    P(FP_NAN); P(FP_INFINITE); P(FP_ZERO); P(FP_SUBNORMAL); P(FP_NORMAL);
    P(FP_ILOGB0); P(FP_ILOGBNAN); P(MATH_ERRNO); P(MATH_ERREXCEPT);
    P(sizeof(float_t)); P(sizeof(double_t));
    printf("%.17g %.17g %g %g\n", M_PI, M_SQRT1_2, (double)HUGE_VALF, (double)HUGE_VALL);
    volatile double d = 2.5;
    volatile float f = 2.5f;
    int e, q;
    double whole;
    printf("%g %g %g %g %g %g\n", acosh(d), cbrt(d), hypot(d, d), expm1(d), log1p(d), tgamma(d));
    printf("%g %g %g %g %g %g\n", (double)hypotf(f, f), (double)cbrtf(f), (double)truncf(f),
           (double)fmaxf(f, 3), (double)fdimf(3, f), (double)exp2f(f));
    printf("%ld %lld %ld %lld %d\n", lrint(d), llrint(d), lround(d), llround(d), ilogb(d));
    printf("%g %g %g %g\n", remainder(7, d), remquo(7, d, &q), scalbn(d, 3), fma(d, d, d));
    printf("%g %g %d %g %g\n", nextafter(d, 3) - d, frexp(d, &e), e, modf(d, &whole), rint(d));
    long double l = 2.25L;
    printf("%Lg %Lg %Lg %Lg %ld %Lg\n", sqrtl(l), fabsl(-l), powl(l, 2), floorl(l), lroundl(l), truncl(-l));
}

static void integers(void) {
    P(sizeof(int_least8_t)); P(sizeof(int_least64_t)); P(sizeof(int_fast8_t)); P(sizeof(int_fast16_t));
    P(sizeof(int_fast32_t)); P(sizeof(uint_fast64_t)); P(sizeof(__INT_FAST16_TYPE__));
    P(INT_LEAST16_MIN); P(INT_FAST16_MAX); P(UINT_FAST8_MAX); P(INTMAX_MIN); P(PTRDIFF_MAX);
    P(SIG_ATOMIC_MIN); P(WCHAR_MAX); P(WINT_MAX); P(INT64_C(1) << 40); P(UINT32_C(1) << 31);
    P(MB_LEN_MAX); P(__WCHAR_MIN__); P(__SIG_ATOMIC_MIN__);
    int64_t big = -5;
    uint_fast32_t uf = 7;
    printf("%" PRId64 " %" PRIuFAST32 " %" PRIx8 " %" PRIXMAX " %" PRIdPTR "\n", big, uf, 255, (uintmax_t)48879,
           (intptr_t)-3);
    signed char c = 0;
    long w = 0;
    printf("%d %d %ld\n", sscanf("-9 123456789012", "%" SCNd8 " %" SCNd64, &c, &w), c, w);
    printf("%jd %jd\n", imaxabs(-42), strtoimax("-0x10", 0, 0));
    imaxdiv_t q = imaxdiv(17, 5);
    div_t dv = div(-17, 5);
    ldiv_t ld = ldiv(100L, 7L);
    lldiv_t lld = lldiv(100LL, -7LL);
    printf("%jd %jd %d %d %ld %ld %lld %lld\n", q.quot, q.rem, dv.quot, dv.rem, ld.quot, ld.rem, lld.quot, lld.rem);
    printf("%lld %lld %llu %g %g\n", atoll("-123456789012"), llabs(-9LL), strtoull("42", 0, 10),
           (double)strtof("1.5", 0), (double)strtold("2.5", 0));
}

static void text(void) {
    char b[32], x[32];
    printf("%d %d %d\n", !!isblank('\t'), !!isgraph(' '), !!isgraph('a'));
    printf("%s %d %zu\n", strpbrk("hello", "lo"), strcoll("a", "b") < 0, strxfrm(b, "abc", sizeof b));
    printf("%d\n", sscanf("12 ab", "%d %s", &(int){0}, x));
    printf("%s %d\n", x, vsum("%d-%s", 12, "v"));
    FILE *f = fopen("h.txt", "w+");
    P(setvbuf(f, 0, _IOFBF, BUFSIZ));
    fputs("line one\nline two\n", f);
    P(ftell(f));
    P(fseek(f, 0, SEEK_SET));
    printf("%s", fgets(b, sizeof b, f));
    int c = getc(f);
    ungetc(c, f);
    printf("%c%c\n", c, fgetc(f));
    rewind(f);
    P(feof(f)); P(ferror(f));
    clearerr(f);
    fclose(f);
    P(remove("h.txt"));
    P(sizeof(fpos_t) > 0);
    struct lconv *lc = localeconv();
    printf("[%s] [%s] %s\n", lc->decimal_point, lc->thousands_sep, setlocale(LC_ALL, 0));
    P(CLOCKS_PER_SEC); P(EOF); P(FILENAME_MAX >= 256); P(L_tmpnam > 0);
}

static void others(void) {
    P(EDOM); P(ERANGE); P(EILSEQ); P(EAGAIN); P(EWOULDBLOCK); P(ENAMETOOLONG); P(ENOTSUP); P(EPIPE);
    P(SIGHUP); P(SIGABRT); P(SIGFPE); P(SIGILL); P(SIGSEGV); P(SIGINT); P(SIGTERM);
    P(1 and not 0); P(6 bitand 3); P(compl 0);
    printf("%a %a %d\n", (double)FLT_TRUE_MIN, DBL_TRUE_MIN, FLT_HAS_SUBNORM + DBL_HAS_SUBNORM);
    P(__alignas_is_defined); P(__alignof_is_defined); P(__bool_true_false_are_defined);
    P(alignof(max_align_t)); P(sizeof(wchar_t)); P(sizeof(max_align_t));
    atomic_int_fast64_t a = 1;
    atomic_char16_t a16 = 2;
    P(atomic_is_lock_free(&a)); P(kill_dependency(a) + a16);
#ifndef va_arg
    puts("no va_arg macro");
#endif
    assert(1 == 1);
#define NDEBUG
#include <assert.h>
    assert(0);
    puts("end");
}

int main(void) {
    math();
    integers();
    text();
    others();
    return 0;
}
