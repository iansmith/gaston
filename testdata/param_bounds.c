/* The bound of an array parameter. The parameter is a pointer, but its bound
   is an expression of the parameter list all the same: it is evaluated on
   entry to the function (C11 6.9.1p10, as gcc does for the outermost bound
   too), and a parameter declared before it hides an enumeration constant or a
   variable of the same name. */
int printf(const char *, ...);
enum { n = 3, m = 2 };
static int g = 7, calls;
static int next(void) { return ++calls; }

static int outer(int k, int a[next()]) { return calls * 10 + k; }
static int post(int k, int a[k++]) { return k; }
static int both(int k, int a[next()][next() + 1]) { return calls * 100 + sizeof *a / sizeof **a; }
static int inner(int k, int (*a)[k += 2]) { return k * 10 + sizeof *a / sizeof **a; }
static int stat(int k, int a[static next()]) { return calls; }
static int qual(int k, int a[const next()]) { return calls; }
static int comma(int k, int a[(next(), 3)]) { return calls; }
static int assign(int k, int a[k = 4], int (*b)[k]) { int c[k += 1]; return sizeof *b / sizeof **b * 10 + sizeof c / sizeof c[0]; }
static int konst(int k, int a[sizeof(int[3])], char b[sizeof(a)]) { return calls + sizeof(b); }


/* gcc evaluates the sizes of the parameters' types first, then the bounds of
   the parameters that are arrays; the bounds of the parameters of a parameter
   are not evaluated. */
static int show(int x) { printf("%d ", x); return x; }
static void order1(int a[show(1)][show(2)][show(3)], int (*b)[show(4)][show(5)], int c[show(6)]) { printf("\n"); }
static void order2(int (*a)[show(1)], int b[show(2)], int (*c)[show(3)], int d[show(4)]) { printf("\n"); }
static void order3(int a[show(1)], void (*f)(int x[show(2)], int (*y)[show(3)]), int (*c)[show(4)]) { printf("\n"); }

static int hides_enum(int n, int (*a)[n]) { return sizeof *a / sizeof **a; }
static int hides_var(int g, int (*a)[g]) { return sizeof *a / sizeof **a; }
static int hides_both(int m, int a[][m], int (*b)[sizeof *a / sizeof **a + n]) { return sizeof *b / sizeof **b; }
static int hides_later(int k, int n, int (*a)[k + n]) { return sizeof *a / sizeof **a + k; }
static int not_yet(int (*a)[n], int n) { return sizeof *a / sizeof **a + n; }
int declared(int n, int (*a)[n], int (*b)[sizeof *a]);
static int after(int (*a)[n], int (*b)[g]) { return sizeof *a / sizeof **a * 10 + sizeof *b / sizeof **b; }

int main(void) {
    int a[8][8];
    printf("%d\n", outer(1, a[0]));
    printf("%d\n", post(5, a[0]));
    calls = 0;
    printf("%d\n", both(1, (void *)a));
    printf("%d\n", inner(5, (void *)a));
    calls = 0;
    printf("%d", stat(1, a[0]));
    printf(" %d", qual(1, a[0]));
    printf(" %d", comma(1, a[0]));
    printf(" %d\n", konst(1, a[0], (void *)a));
    printf("%d %d %d %d %d\n", hides_enum(5, 0), hides_var(6, 0), hides_both(4, 0, 0), hides_later(1, 2, 0), not_yet(0, 9));
    printf("%d %d %d\n", after(0, 0), n, g);
    printf("%d\n", assign(1, a[0], 0));
    order1(0, 0, 0);
    order2(0, 0, 0, 0);
    order3(0, 0, 0);
    return 0;
}
