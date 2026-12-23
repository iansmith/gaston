/* sscanf stores what the length modifier says, and writes no further. */
extern int sscanf(const char *s, const char *fmt, ...);
extern int printf(const char *fmt, ...);
extern int strcmp(const char *a, const char *b);

int main(void) {
    float f[2] = {0, 7};
    double d = 0;
    long double e = 0;
    int i[2] = {0, 7};
    short h[2] = {0, 7};
    signed char b[2] = {0, 7};
    char c[3] = {0, 7, 7};
    char s[5] = {7, 7, 7, 7, 7};
    long l = 0;
    long long q = 0;
    unsigned u = 0;
    int n;

    n = sscanf("1.5 -2.25 3.5", "%f %lf %Lf", &f[0], &d, &e);
    printf("%d %.2f %.0f %.2f %.1f\n", n, f[0], f[1], d, (double)e);
    n = sscanf("-3 -4 -5 X", "%d %hd %hhd %c", &i[0], &h[0], &b[0], &c[0]);
    printf("%d %d %d %d %d %d %d %c %d\n", n, i[0], i[1], h[0], h[1], b[0], b[1], c[0], c[1]);
    n = sscanf("-6 -7 4000000000", "%ld %lld %u", &l, &q, &u);
    printf("%d %ld %lld %u\n", n, l, q, u);
    n = sscanf("abcdefg", "%3s", s);
    printf("%d %d %d\n", n, strcmp(s, "abc") == 0, s[4]);
    return 0;
}
