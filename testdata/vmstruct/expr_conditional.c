// Conditional and comma expressions of such structures as the source of an assignment.
#include <stdio.h>
#include <string.h>
static void f(int n, int w) {
  struct S { int a[n]; char k; } a, b, c, *p;
  for (int i = 0; i < n; i++) { a.a[i] = 10 + i; b.a[i] = 20 + i; }
  a.k = 'a'; b.k = 'b';
  c = w ? a : b;
  printf("%c %d ", c.k, c.a[n - 1]);
  c = (w++, w > 1 ? b : a);
  printf("%c %d ", c.k, c.a[n - 1]);
  p = w & 1 ? &a : &b;
  printf("%c %d ", p->k, (w & 1 ? &b : &a)->a[0]);
  c = w == 7 ? a : w == 1 ? b : a;
  printf("%c %d w=%d\n", c.k, c.a[0], w);
}
int main(void) { f(1, 0); f(4, 1); f(4, 0); return 0; }
