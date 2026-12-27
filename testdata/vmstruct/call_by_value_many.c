// Several such arguments, in registers and on the stack, beside doubles.
#include <stdio.h>
#include <string.h>
static int callee(int n, struct S { short a[n]; } s, double d, int b, int c, int d1, int e, int f, struct S t, struct S u, int z) {
  int r = 0;
  for (int i = 0; i < n; i++) r = r * 3 + s.a[i] + t.a[i] * 2 + u.a[i] * 5;
  return r + b + c + d1 + e + f + (int)d + z * 1000;
}
static void f(int n) {
  struct S { short a[n]; } s, t;
  int (*volatile g)(int, struct S, double, int, int, int, int, int, struct S, struct S, int) = (void *)callee;
  for (int i = 0; i < n; i++) { s.a[i] = i; t.a[i] = 1; }
  printf("%d\n", g(n, s, 2.5, 1, 2, 3, 4, 5, t, s, 6));
}
int main(void) { f(1); f(3); f(7); return 0; }
