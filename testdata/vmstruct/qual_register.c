// register and auto objects.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  register struct S { int k; int a[n]; int z; } s; auto struct S t;
  s.k = 1; s.z = 2; t = s;
  printf("%d %d %d\n", t.k, t.z, (int)sizeof s);
}
int main(void) { f(1); f(4); return 0; }
