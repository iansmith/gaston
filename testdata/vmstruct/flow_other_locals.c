// Other locals, plain arrays of run-time bound and calls beside such objects stay apart.
#include <stdio.h>
#include <string.h>
static long id(long a, long b, long c, long d, long e, long f_, long g, long h, long i, long j) { return a + b * 2 + c * 3 + d + e + f_ + g + h + i * 7 + j * 9; }
static void f(int n) {
  int a = 1; int v[n]; struct S { char x[n]; int k; } s; double d = 2.5; int w[n + 1]; struct S t; long z = 77;
  for (int i = 0; i < n; i++) { v[i] = i; w[i] = i * 2; s.x[i] = i * 3; t.x[i] = i * 4; }
  w[n] = 5; s.k = 6; t.k = 7;
  long r = id(1, 2, 3, 4, 5, 6, 7, 8, s.k, t.k);
  int x = 0;
  for (int i = 0; i < n; i++) x += v[i] + w[i] + s.x[i] + t.x[i];
  printf("%d %.1f %ld %ld %d %d %d %d\n", a, d, z, r, x, w[n], s.k, t.k);
}
int main(void) { f(1); f(2); f(9); f(12); return 0; }
