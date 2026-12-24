/* A conditional expression with one void operand is void (GNU C; ISO C
   requires both to be void, C11 6.5.15p3): the operand chosen is evaluated
   and its value is dropped, whatever the type of the other one. */
int printf(const char *, ...);
struct s { long a[4]; };
static int calls, values[4], *p = values;
static struct s agg = { { 1, 2, 3, 4 } };
static double d = 2.5;
static void call(void) { calls++; }
static int *next(void) { return p++; }
static struct s copy(void) { agg.a[0]++; return agg; }
static double half(void) { return d /= 2; }

int main(void) {
    for (int c = 0; c < 2; c++) {
        c ? next() : call();
        c ? call() : next();
        c ? copy() : call();
        c ? call() : copy();
        c ? half() : call();
        c ? call() : (void)half();
        c ? (void)next() : call();
        (c ? call() : next()), (c ? next() : call());
        printf("%d: calls %d, pointer %d, struct %ld, double %g\n", c, calls, (int)(p - values), agg.a[0], d);
    }
    return 0;
}
