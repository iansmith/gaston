// Assignment copies the whole object at its run-time size; neighbours stay as they are.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct S { char k; short a[n]; char e; };
  struct S x, y[3];
  memset(y, 0x11, sizeof y);
  memset(&x, 0x22, sizeof x);
  for (int i = 0; i < n; i++) x.a[i] = 100 + i;
  x.k = 1; x.e = 2;
  y[1] = x;
  int ok = 1;
  for (int i = 0; i < n; i++) ok &= y[1].a[i] == 100 + i && y[0].a[i] == 0x1111 && y[2].a[i] == 0x1111;
  printf("%d %d %d %d %d %d %d\n", ok, y[1].k, y[1].e, y[0].k, y[0].e, y[2].k, y[2].e);
}
int main(void) { for (int n = 1; n < 40; n += 3) f(n); return 0; }
