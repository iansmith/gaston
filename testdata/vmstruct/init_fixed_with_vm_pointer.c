// A structure of fixed size with a pointer to an array of run-time bound takes any initializer.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  int v[n];
  for (int i = 0; i < n; i++) v[i] = i;
  struct S { int (*p)[n]; int k; } s = { &v, 7 }, t = s, a[2] = { { &v, 1 }, { .k = 2 } };
  printf("%d %d %d %d %d %d\n", (int)sizeof s, (*t.p)[n - 1], t.k, a[0].k, a[1].k, a[1].p == 0);
}
int main(void) { f(1); f(5); return 0; }
