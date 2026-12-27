// The ABI: behind eight integer arguments the address of the copy takes one stack slot of 8 bytes; the copy of a structure aligned to 16 is aligned.
#include <stdio.h>
#include <string.h>
static long callee(int a, int b, int c, int d, int e, int f, int g, int n, long *p, char q, long double *r, int z) {
  long t = a + b + c + d + e + f + g;
  for (int i = 0; i < n; i++) t = t * 10 + p[i] + (int)r[i];
  return t * 100 + q * 10 + z + ((unsigned long)r % 16 != 0) * 1000000;
}
static void f(int n) {
  struct S { long a[n]; } s;
  struct T { long double a[n]; } t;
  long (*volatile g)(int, int, int, int, int, int, int, int, struct S, char, struct T, int) = (void *)callee;
  for (int i = 0; i < n; i++) { s.a[i] = i + 1; t.a[i] = i; }
  printf("%ld\n", g(1, 0, 0, 0, 0, 0, 0, n, s, 4, t, 5));
}
int main(void) { f(1); f(2); f(4); return 0; }
