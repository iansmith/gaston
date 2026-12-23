/* __builtin_choose_expr is one of its two operands, type and all; the other
 * is not evaluated. */
extern int printf(const char *fmt, ...);

int calls;
int next(void) { return ++calls; }

int main(void) {
    int a = __builtin_choose_expr(1, 10, next());
    double b = __builtin_choose_expr(sizeof(int) == 8, next(), 2.5);
    printf("%d %.1f %d %d\n", a, b, (int)sizeof(__builtin_choose_expr(0, 1, 2.5)), calls);
    return 0;
}
