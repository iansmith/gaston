// Passing by value (the callee's own structure type in its parameter list, through a pointer): the callee has a copy.
#include <stdio.h>
#include <string.h>
static int callee(int n, struct S { char a[n]; int k; } s, int z) {
  int t = s.k * 1000 + s.a[n - 1] * 10 + z + (int)sizeof s;
  memset(&s, 0, sizeof s);
  return t;
}
static void f(int n) {
  struct S { char a[n]; int k; } s;
  int (*volatile g)(int, struct S, int) = (void *)callee;
  memset(s.a, 4, n); s.k = n + 1;
  printf("%d ", g(n, s, 3)); printf("%d %d\n", s.k, s.a[n - 1]);
}
int main(void) { for (int n = 1; n < 40; n += 5) f(n); return 0; }
