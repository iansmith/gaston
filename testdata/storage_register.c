/* "register" and "auto" are storage classes of ordinary automatic objects. */
int printf(const char *, ...);
struct pair { int a, b[2]; };
static int sum(register const int *p, register int n) {
    register int total = 0;
    for (register int i = 0; i < n; i++)
        total += p[i];
    return total;
}
static int fact(register int n);
static int fact(int n) {
    auto int r = 1;
    register long k;
    for (k = 2; k <= n; k++)
        r *= (int)k;
    return r;
}
int main(void) {
    auto int v[4] = {1, 2, 3, 4};
    auto struct pair p = {5, {6, 7}};
    register struct pair s = p;
    register struct pair *q = &(struct pair){8, {9, 10}};
    register unsigned char c = 250;
    register double d = 1.5;
    c += 10;
    d *= p.a;
    {
        auto int v = 40;
        register int p = v + 2;
        printf("%d\n", p);
    }
    printf("%d %d %d\n", sum(v, 4), fact(5), p.a + p.b[0] + p.b[1]);
    printf("%d %d %d\n", q->a, sum(q->b, 2), c);
    printf("%.2f %d %d\n", d, (int)sizeof s, s.a);
    return 0;
}
