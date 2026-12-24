// Variable length array types in the bounds of parameters: the sizes are computed
// on entry to the function, with their side effects.
#include <stdio.h>
static int say(int v) { printf("<%d>", v); return v; }
static int f(int n, int a[sizeof(int[say(n++)])]) { return n; }
static int g(int n, int (*a)[sizeof(char[say(n++)])], int (*b)[sizeof(char[n])]) { return sizeof *a + 1000 * sizeof *b; }
static int h(int n, int a[n ? sizeof(int[say(n)]) : 1], int b[say(7)]) { return n; }
static int k(n, a) int n; int (*a)[sizeof(char[say(n)])]; { return sizeof *a; }
static int l(int n, typeof(char[sizeof(char[say(n + 1)])]) *a, int m) { return sizeof *a + m; }
static int u(int n, int (*g)(int m, int a[sizeof(int[say(m)])]), int b[sizeof(int[say(n)])][2]) { return g(n, 0) + b[1][1]; }
static int v(int m, int a[sizeof(int[say(m)])]) { return m; }
static int o(n, a) int n; int (*a)[sizeof __func__ + sizeof(char[n])]; { return sizeof *a; }
static int rec(int n, char (*p)[sizeof(char[n])]) { return n ? sizeof *p + 10 * rec(n - 1, 0) + sizeof *p : 0; }
int main(void) {
    int b[2][2] = {{1, 2}, {3, 4}};
    printf(" %d\n", f(3, 0)); printf(" %d\n", g(3, 0, 0)); printf(" %d\n", h(0, 0, 0)); printf(" %d\n", h(2, 0, 0));
    printf(" %d\n", k(5, 0)); printf(" %d\n", l(6, 0, 100)); printf(" %d\n", u(8, v, b)); printf(" %d\n", rec(3, 0));
    printf("%d\n", o(7, 0));
    return 0;
}
