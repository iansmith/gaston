// A member of a comma expression, and of an assignment.
#include <stdio.h>
#include <string.h>
static int f(int n) {
  struct S { int a[n]; int k; } a, b;
  for (int i = 0; i < n; i++) a.a[i] = 10 + i;
  a.k = 3;
  int i = 0;
  int r = (i++, a).k + (i++, a).a[n - 1];
  r = r * 100 + (b = a).a[0];
  return r * 10 + i + b.k;
}
int main(void) { printf("%d %d\n", f(1), f(5)); return 0; }
