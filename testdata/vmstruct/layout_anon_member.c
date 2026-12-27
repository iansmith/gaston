// Anonymous structure and union members of run-time size.
#include <stdio.h>
#include <string.h>
#define OFF(s, m) ((int)((char *)&(s).m - (char *)&(s)))
static void f(int n) {
  struct S { char k; struct { short a[n]; int z; }; union { char u[n]; long l; }; char e; } s;
  printf("%d %d %d %d %d size %d\n", OFF(s, a), OFF(s, z), OFF(s, u), OFF(s, l), OFF(s, e), (int)sizeof s);
  memset(&s, 0, sizeof s);
  s.k = 1; s.z = 2; s.l = 0; s.e = 4;
  for (int i = 0; i < n; i++) { s.a[i] = i + 1; s.u[i] = i + 2; }
  printf("%d %d %d %d %d\n", s.k, s.a[n - 1], s.z, s.u[n - 1], s.e);
}
int main(void) { f(1); f(2); f(3); f(9); return 0; }
