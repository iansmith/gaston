// Passing to a variadic function and va_arg of such a type (20020412-1), mixed with others, sizes below and above 16.
#include <stdio.h>
#include <string.h>
#include <stdarg.h>
static int sum(int n, ...) {
  struct S { char a[n]; } d;
  va_list ap;
  int t = 0;
  va_start(ap, n);
  d = va_arg(ap, typeof(d));
  for (int i = 0; i < n; i++) t += d.a[i];
  t = t * 10 + va_arg(ap, int);
  t = t * 10 + (int)va_arg(ap, double);
  for (int k = 0; k < 8; k++) { d = va_arg(ap, struct S); t = t * 2 + d.a[n - 1]; }
  t = t * 10 + va_arg(ap, int);
  t = t * 10 + (int)va_arg(ap, double);
  va_end(ap);
  return t;
}
static void f(int n) {
  struct S { char a[n]; } x, y;
  for (int i = 0; i < n; i++) { x.a[i] = i % 5; y.a[i] = 1; }
  printf("%d\n", sum(n, x, 7, 8.0, x, y, x, y, y, y, x, x, 4, 5.0));
}
int main(void) { f(1); f(5); f(8); f(16); f(17); f(33); return 0; }
