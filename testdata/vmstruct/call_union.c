// A union of run-time size by value.
#include <stdio.h>
#include <string.h>
static int callee(int n, union { int k; char a[n]; } u) { return u.a[n - 1] * 10 + u.a[0]; }
static void f(int n) {
  union U { int k; char a[n]; } u;
  int (*volatile g)(int, union U) = (void *)callee;
  memset(&u, 2, sizeof u); u.a[n - 1] = 3;
  printf("%d\n", g(n, u));
}
int main(void) { f(1); f(4); f(5); f(20); return 0; }
