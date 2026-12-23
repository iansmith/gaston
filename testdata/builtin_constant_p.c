/* __builtin_constant_p is 1 for a constant expression, without evaluating
 * its argument. */
extern int printf(const char *fmt, ...);

int calls;
int next(void) { return ++calls; }

int main(void) {
    int x = 3;
    int a = __builtin_constant_p(1 + 2), b = __builtin_constant_p("s");
    int c = __builtin_constant_p(x), d = __builtin_constant_p(next());
    printf("%d %d %d %d %d\n", a, b, c, d, calls);
    return 0;
}
