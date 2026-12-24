/* long double arguments beyond the registers, to the library and to a
 * program's own va_arg, mixed with other arguments; and %Lf read back. */
#include <stdarg.h>
#include <stdio.h>

struct pair {
    long a, b, c;
};

static void mine(const char *kinds, ...) {
    va_list ap;
    va_start(ap, kinds);
    for (const char *k = kinds; *k; k++) {
        if (*k == 'L')
            printf("%g ", (double)va_arg(ap, long double));
        else if (*k == 'd')
            printf("%g ", va_arg(ap, double));
        else if (*k == 's') {
            struct pair p = va_arg(ap, struct pair);
            printf("{%ld %ld %ld} ", p.a, p.b, p.c);
        } else
            printf("%d ", va_arg(ap, int));
    }
    printf("\n");
    va_end(ap);
}

static void through(const char *fmt, ...) {
    va_list ap, again;
    va_start(ap, fmt);
    va_copy(again, ap);
    vprintf(fmt, ap);
    char buf[256];
    int n = vsnprintf(buf, sizeof buf, fmt, again);
    printf("%d %s", n, buf);
    va_end(again);
    va_end(ap);
}

int main(void) {
    printf("%.1Lf %.1Lf %.1Lf %.1Lf %.1Lf %.1Lf %.1Lf %.1Lf %.1Lf %.1Lf %.1Lf %.1Lf %d\n", 1.0L, 2.0L, 3.0L, 4.0L, 5.0L,
           6.0L, 7.0L, 8.0L, 9.0L, 10.0L, 11.0L, 12.0L, 13);
    /* Doubles and ints in the registers and on the stack between them. */
    printf("%Lg %g %d %Lg %g %d %Lg %g %d %Lg %g %d %Lg %g %d %Lg %g %d %Lg %g %d %Lg %g %d %Lg %g %d %Lg %g %d\n", 1.5L,
           2.5, 3, 4.5L, 5.5, 6, 7.5L, 8.5, 9, 10.5L, 11.5, 12, 13.5L, 14.5, 15, 16.5L, 17.5, 18, 19.5L, 20.5, 21, 22.5L,
           23.5, 24, 25.5L, 26.5, 27, 28.5L, 29.5, 30);
    /* After an int on the stack, a long double is aligned anew. */
    printf("%d %d %d %d %d %d %d %d %Lg %Lg %Lg %Lg %Lg %Lg %Lg %Lg %d %Lg %d %Lg\n", 1, 2, 3, 4, 5, 6, 7, 8, 1.0L, 2.0L,
           3.0L, 4.0L, 5.0L, 6.0L, 7.0L, 8.0L, 9, 10.0L, 11, 12.0L);
    printf("%10.3Le %-8.2LF| %+Lg %La %Lg\n", 1234.5L, 2.25L, 3.0L, 1.0L, 1e300L);
    printf("%2$s %1$Lg %3$d %4$Lg\n", 6.5L, "positions", 7, 8.5L);
    through("%Lg %Lg %Lg %Lg %Lg %Lg %Lg %Lg %Lg %Lg %d\n", 1.0L, 2.0L, 3.0L, 4.0L, 5.0L, 6.0L, 7.0L, 8.0L, 9.0L, 10.0L, 11);

    struct pair p = {1, 2, 3};
    mine("LLLLLLLLLLLL", 1.0L, 2.0L, 3.0L, 4.0L, 5.0L, 6.0L, 7.0L, 8.0L, 9.0L, 10.0L, 11.0L, 12.0L);
    mine("sLLLLLLLLLLiL", p, 1.0L, 2.0L, 3.0L, 4.0L, 5.0L, 6.0L, 7.0L, 8.0L, 9.0L, 10.0L, 11, 12.0L);
    mine("iiiiiiiisLdLsiL", 1, 2, 3, 4, 5, 6, 7, 8, p, 9.0L, 10.5, 11.0L, p, 12, 13.0L);

    long double a = 0, b = 0, c = 0;
    double d = 0;
    int n = sscanf("1.25 -2.5e1 3.75 4.5", "%Lf %Le %Lg %lf", &a, &b, &c, &d);
    printf("sscanf %d %Lg %Lg %Lg %g\n", n, a, b, c, d);
    static char text[] = "5.25 6.5 7";
    FILE *f = fmemopen(text, sizeof text - 1, "r");
    int k = 0;
    a = b = 0;
    n = fscanf(f, "%Lf %*Lf %d", &a, &k);
    printf("fscanf %d %Lg %d\n", n, a, k);
    n = scanf("%Lf %Lg %d", &a, &b, &k);
    printf("scanf %d %Lg %Lg %d\n", n, a, b, k);
    return 0;
}
