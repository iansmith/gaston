// The ABI: a variadic argument of such a type is the address of a copy too.
#include <stdio.h>
#include <string.h>
#include <stdarg.h>
static int callee(int n, ...) {
  va_list ap; va_start(ap, n);
  int *p = va_arg(ap, int *), t = 0;
  for (int i = 0; i < n; i++) t = t * 10 + p[i];
  t = t * 10 + va_arg(ap, int);
  va_end(ap);
  return t;
}
static void f(int n) {
  struct S { int a[n]; } s;
  for (int i = 0; i < n; i++) s.a[i] = i + 1;
  printf("%d\n", callee(n, s, 9));
}
int main(void) { for (int n = 1; n < 8; n++) f(n); return 0; }
