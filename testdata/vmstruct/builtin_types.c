// __builtin_types_compatible_p, __builtin_choose_expr, __builtin_constant_p of sizeof.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct A { int a[n]; } a; struct B { int a[n]; } b;
  printf("%d %d %d ", __builtin_types_compatible_p(typeof(a), struct A), __builtin_types_compatible_p(struct A, struct B), __builtin_types_compatible_p(struct A *, void *));
  printf("%d %d\n", (int)sizeof(__builtin_choose_expr(1, a, 0)), (int)sizeof b);
}
int main(void) { f(1); f(4); return 0; }
