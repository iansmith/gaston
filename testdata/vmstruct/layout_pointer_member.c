// A member that points to an array of run-time bound beside one that is such an array.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  int v[2][n];
  for (int i = 0; i < 2; i++) for (int j = 0; j < n; j++) v[i][j] = i * 10 + j;
  struct S { char c[n]; int (*p)[n]; int (*q[n])[n]; char e; } s;
  s.p = v; s.q[n - 1] = v + 1; s.e = 3;
  printf("%d %d %d %d %d %d\n", (int)sizeof s, (int)sizeof *s.p, (int)sizeof s.q, s.p[1][n-1], (*s.q[n-1])[0], (int)((char *)(s.p + 1) - (char *)s.p));
}
int main(void) { for (int n = 1; n < 6; n++) f(n); return 0; }
