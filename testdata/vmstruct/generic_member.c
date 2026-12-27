// _Generic where the structure is no association: the member of an expression, default.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct A { int a[n]; short k; } a;
  printf("%d %d %d\n", _Generic(a.a, int *: 1, default: 2), _Generic(a.k, short: 3, default: 4), _Generic(a, int: 5, default: 6));
}
int main(void) { f(2); return 0; }
