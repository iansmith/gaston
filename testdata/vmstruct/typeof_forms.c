// typeof of an object, a member and a pointer target; objects of these types.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct S { char a[n]; int k; } s, *p = &s;
  typeof(s) t; typeof(*p) u; typeof(s.a) v; typeof(struct S) w[2]; __typeof__(p) q = &t;
  s.k = 4; memset(s.a, 1, n);
  t = s; u = t; w[1] = u;
  memcpy(v, w[1].a, sizeof v);
  printf("%d %d %d %d %d %d\n", (int)sizeof t, (int)sizeof v, (int)sizeof w, w[1].k, v[n - 1], q->k);
}
int main(void) { f(1); f(4); f(5); return 0; }
