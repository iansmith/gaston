// "{ }" is the one initializer allowed (from gcc 13): all zero.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct S { char k; int a[n]; long z; } s = { }, t[2] = { }, u[n] = { };
  union U { int a[n]; char c; } v = { };
  int nz = v.c;
  for (int i = 0; i < n; i++) nz |= s.a[i] | t[0].a[i] | t[1].a[i] | v.a[i] | u[n - 1].a[i] | u[0].a[i];
  printf("%d %d %ld %ld %ld\n", nz, s.k, s.z, t[1].z, u[n - 1].z);
}
static void dirty(int n) { volatile char b[4000]; for (int i = 0; i < 4000; i++) b[i] = n; }
int main(void) { dirty(1); f(1); dirty(2); f(5); dirty(3); f(9); return 0; }
