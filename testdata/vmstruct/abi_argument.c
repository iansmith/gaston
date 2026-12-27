// The ABI: such an argument is passed as the address of a copy, whatever its size.
#include <stdio.h>
#include <string.h>
static int callee(int n, int *p, int z) { int t = 0; for (int i = 0; i < n; i++) { t = t * 10 + p[i]; p[i] = -1; } return t * 10 + z; }
static void f(int n) {
  struct S { int a[n]; } s;
  int (*volatile g)(int, struct S, int) = (void *)callee;
  for (int i = 0; i < n; i++) s.a[i] = i + 1;
  printf("%d ", g(n, s, 9)); printf("%d\n", s.a[0]);
}
int main(void) { for (int n = 1; n < 8; n++) f(n); return 0; }
