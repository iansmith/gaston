// A conditional with one const operand; a conditional inside a statement expression.
#include <stdio.h>
#include <string.h>
static void f(int n, int w) {
  struct A { char a[n]; char k; } a, c; const struct A b = { };
  a.k = 4; memset(a.a, 1, n);
  c = w ? a : b;
  printf("%d ", c.k);
  c = ({ w ? b : a; });
  printf("%d\n", c.k);
}
int main(void) { f(1, 0); f(5, 1); return 0; }
