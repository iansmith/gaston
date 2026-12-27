// Arguments that are a statement expression, a comma expression, an assignment, an element, a dereference.
#include <stdio.h>
#include <string.h>
static int callee(int n, struct S { char a[n]; int k; } s) { int t = s.k * 10 + s.a[n - 1]; s.k = 0; return t; }
static void f(int n) {
  struct S { char a[n]; int k; } a, b, c[2], *p = c;
  int (*volatile g)(int, struct S) = (void *)callee;
  memset(&a, 1, sizeof a); a.k = 5; b = a; b.k = 6; c[0] = a; c[1] = b;
  int i = 0;
  printf("%d ", g(n, ({ struct S t; t = b; t; })));
  printf("%d ", g(n, (i++, a)));
  printf("%d ", g(n, a = b));
  printf("%d ", g(n, c[i]));
  printf("%d ", g(n, *p));
  printf("%d %d %d %d", i, a.k, c[1].k, p->k);
  printf("\n");
}
int main(void) { f(2); return 0; }
