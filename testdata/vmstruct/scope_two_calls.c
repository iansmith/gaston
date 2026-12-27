// Recursion: each call has its own size.
#include <stdio.h>
#include <string.h>
static int f(int n) {
  struct S { char a[n]; int k; } s;
  s.k = n; memset(s.a, n, n);
  int r = n > 1 ? f(n - 1) : 0;
  return r + s.k * (int)sizeof s + s.a[n - 1];
}
int main(void) { printf("%d %d\n", f(1), f(12)); return 0; }
