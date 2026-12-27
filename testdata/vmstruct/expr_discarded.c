// Such structures as expression statements, in void casts, and cast to their own type.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct S { int a[n]; int k; } a, b;
  memset(&a, 0, sizeof a); a.k = 4;
  a; (void)a; a.k; (struct S)a; b = (struct S)a;
  printf("%d\n", b.k);
}
int main(void) { f(2); return 0; }
