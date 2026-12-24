#define _GNU_SOURCE
#include <stdlib.h>
#include <locale.h>
#include <stdio.h>
static int by(const void *a, const void *b, void *arg) {
    return (*(const int *)a - *(const int *)b) * *(int *)arg;
}
int main(void) {
    int v[] = {3, 1, 4, 1, 5, 9, 2, 6}, down = -1;
    qsort_r(v, 8, sizeof v[0], by, &down);
    for (int i = 0; i < 8; i++) printf("%d", v[i]);
    printf("\n");
    printf("%d ", setenv("GV", "one", 1));
    printf("%s\n", getenv("GV"));
    setenv("GV", "two", 0);
    printf("%s ", getenv("GV"));
    printf("%d ", unsetenv("GV"));
    printf("%d\n", getenv("GV") == NULL);
    static char pair[] = "PV=3";
    printf("%d ", putenv(pair));
    printf("%s\n", getenv("PV"));
    char opts[] = "ro,size=10", *p = opts, *val;
    char ro[] = "ro", size[] = "size";
    char *const names[] = {ro, size, NULL};
    while (*p) { int k = getsubopt(&p, names, &val); printf("%d=%s ", k, val ? val : "-"); }
    printf("\n");
    unsigned short x[3] = {1, 2, 3}, seed[3] = {4, 5, 6}, param[7] = {1, 2, 3, 5, 0, 0, 11};
    srand48(7);
    printf("%.12f ", drand48()); printf("%ld ", lrand48()); printf("%ld\n", mrand48());
    printf("%.12f ", erand48(x)); printf("%ld ", nrand48(x)); printf("%ld\n", jrand48(x));
    printf("%d ", seed48(seed) != NULL); printf("%ld\n", lrand48());
    lcong48(param);
    printf("%ld\n", lrand48());
    printf("%s ", l64a(123456)); printf("%ld\n", a64l("zzz"));
    unsigned int r = 5, again = 5;
    int first = rand_r(&r);
    printf("%d\n", first == rand_r(&again));
    srandom(3);
    long a = random();
    srandom(3);
    printf("%d\n", a == random());
    int *m = reallocarray(NULL, 4, sizeof *m);
    printf("%d ", m != NULL);
    printf("%d\n", reallocarray(m, (size_t)-1 / 2, 8) == NULL);
    free(m);
    void *al = memalign(256, 10), *pg = valloc(10);
    printf("%d %d\n", (int)((unsigned long)al % 256), (int)((unsigned long)pg % 4096));
    int dec, sign;
    char g[32];
    printf("%s ", ecvt(-12.5, 4, &dec, &sign)); printf("%d %d ", dec, sign);
    printf("%s ", fcvt(3.25, 1, &dec, &sign)); printf("%d %d %s\n", dec, sign, gcvt(0.5, 3, g));
    locale_t c = newlocale(LC_ALL_MASK, "C", (locale_t)0);
    printf("%.3f %.3f %.3Lf\n", strtod_l("1.5", NULL, c), strtof_l("2.5", NULL, c), strtold_l("3.5", NULL, c));
    char t1[] = "/nonexistent-dir/XXXXXX", t2[] = "tXXXXXX", t3[] = "tXXXXXX.c", t4[] = "tXXXXXX.o", t5[] = "uXXXXXX";
    printf("%d %d %d %d ", mkstemp(t1) < 0, mkstemp(t2) >= 0, mkstemps(t3, 2) >= 0, mkostemps(t4, 2, 0) >= 0);
    printf("%d\n", mktemp(t5)[0]);
    return 0;
}
