// A parameter that is an array of such structures, one and two dimensions; stepping in the callee.
#include <stdio.h>
#include <string.h>
static int a(int n, struct P { char a[n]; int k; } s[], int i) { return s[i].k + (int)sizeof *s; }
static int b(int n, struct Q { char a[n]; int k; } s[][n], int i, int j) { return s[i][j].k + (int)sizeof *s; }
int main(void) {
  for (int n = 1; n < 7; n++) {
    struct S { char a[n]; int k; } s[n + 1], t[2][n];
    for (int i = 0; i <= n; i++) s[i].k = i * 100;
    for (int i = 0; i < n; i++) t[0][i].k = -i, t[1][i].k = i * 1000;
    printf("%d %d\n", a(n, (void *)s, n), b(n, (void *)t, 1, n - 1));
  }
  return 0;
}
