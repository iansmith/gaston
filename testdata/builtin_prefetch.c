/* __builtin_prefetch only evaluates its arguments. */
extern int printf(const char *fmt, ...);

int main(void) {
    int a[4];
    int *p = a;
    __builtin_prefetch(p++);
    __builtin_prefetch(p++, 1, 3);
    __builtin_prefetch(0);
    printf("%d\n", (int)(p - a));
    return 0;
}
