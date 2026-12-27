// const and volatile objects and pointers; members keep the qualifier.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct S { char a[n]; int k; };
  struct S s; memset(&s, 3, sizeof s); s.k = 5;
  const struct S *c = &s; volatile struct S v; const struct S z = { };
  v = s; v.k += c->k; v.k++;
  struct S t; t = v; const struct S *q = &t;
  volatile struct S w[2]; w[1] = v;
  printf("%d %d %d %d %d %d %d\n", v.k, q->k, q->a[n - 1], z.k, w[1].k, (int)sizeof v, (int)sizeof *c);
}
int main(void) { f(1); f(6); return 0; }
