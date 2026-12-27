// offsetof and sizeof after the bound changed.
#include <stdio.h>
#include <string.h>
#include <stddef.h>
static void f(int n) {
  struct S { char a[n]; int k; } s;
  n = 1000;
  printf("%d %d %d\n", (int)offsetof(struct S, k), (int)sizeof(struct S), (int)((char *)&s.k - (char *)&s));
}
int main(void) { f(1); f(9); return 0; }
