// Chained assignment, self assignment, the value of an assignment.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct S { int a[n]; int k; } a, b, c, *p = &b;
  for (int i = 0; i < n; i++) a.a[i] = i * i;
  a.k = 9;
  c = *p = a;
  p = &c; *p = c;
  a.k = 10; a.a[n - 1] = 0;
  printf("%d %d %d %d %d\n", b.k, c.k, b.a[n-1], c.a[n-1], (b = a).k);
  printf("%d %d\n", (c = b = a).a[n - 1], c.k);
}
int main(void) { f(1); f(3); f(10); return 0; }
