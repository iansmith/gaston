// Arrays of run-time bound of such structures, two dimensions, a typedef name.
#include <stdio.h>
#include <string.h>
static void f(int n, int m) {
  struct S { char a[n]; short k; };
  typedef struct S T[m][2];
  struct S s[m];
  T t;
  for (int i = 0; i < m; i++) { s[i].k = i; s[i].a[n - 1] = i + 1; for (int j = 0; j < 2; j++) { t[i][j].k = i * 2 + j; t[i][j].a[n - 1] = -i; } }
  int x = 0;
  for (int i = 0; i < m; i++) x += s[i].k * 3 + s[i].a[n - 1] + t[i][0].k + t[i][1].k * 5 + t[i][1].a[n - 1];
  printf("%d %d %d %d %d\n", x, (int)sizeof s, (int)sizeof t, (int)sizeof t[0], (int)((char *)&t[m-1][1].k - (char *)t));
}
int main(void) { for (int n = 1; n < 5; n++) for (int m = 1; m < 4; m++) f(n, m); return 0; }
