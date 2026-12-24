int printf(const char *, ...);
static int calls;
static int next(int n) { calls++; return n; }
static int param(int n, typeof(int[n][n]) a) { return a[1][1] + (int)sizeof *a; }
static int last(int n, ...) {
    __builtin_va_list ap;
    __builtin_va_start(ap, n);
    int r = (*__builtin_va_arg(ap, int (*)[next(n)]))[n - 1];
    __builtin_va_end(ap);
    return r;
}
static int f(int n) {
    typeof(int[next(n)]) v, *w = &v;
    n++;
    typeof(int[n][3]) m;
    typedef typeof(char[next(n) + 1]) T;
    n++;
    T t;
    typeof(typeof(v)) copy;
    copy[1] = 4;
    v[2] = 7;
    m[2][1] = 9;
    typeof(short[n]) *p[2];
    return (*w)[2] + m[2][1] + copy[1] + (int)(sizeof v + sizeof m + sizeof t + sizeof **p + sizeof(typeof(int[n]) *));
}
int main(void) {
    printf("%d %d\n", f(3), calls);
    int a[2][2] = {{1, 2}, {3, 4}};
    printf("%d %d %d\n", param(2, a), last(2, &a[0]), calls);
    int s = 0;
    for (int n = 1; n < 4; n++) {
        const typeof(long[n]) *q = 0;
        s = s * 100 + (int)sizeof *q;
    }
    printf("%d\n", s);
    return 0;
}
