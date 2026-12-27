// Assignment of a nested structure of run-time size, from and to an object of its own and an element.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct A { char c; struct I { char a[n]; short h; } i, v[n]; int k; } a, b, *p = &b;
  struct I z;
  memset(&a, 1, sizeof a); memset(&b, 2, sizeof b);
  a.i.h = 7; z = a.i; p->v[n - 1] = z; b.i = p->v[n - 1]; b.i.h++;
  a.v[0] = p->i;
  printf("%d %d %d %d %x %d %d\n", b.i.h, b.i.a[n - 1], b.v[n - 1].h, a.v[0].h, b.k, b.c, (int)sizeof b);
}
int main(void) { for (int n = 1; n < 6; n++) f(n); return 0; }
