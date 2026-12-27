// int a[n][3], int b[3][n], int c[n][m]; sizes of rows and elements; element addressing.
#include <stdio.h>
#include <string.h>
#define OFF(s, m) ((int)((char *)&(s).m - (char *)&(s)))
static void f(int n, int m) {
  struct S { char k; int a[n][3]; short b[3][n]; char c[n][m]; long z; } s;
  printf("%d %d %d %d size %d\n", OFF(s, a), OFF(s, b), OFF(s, c), OFF(s, z), (int)sizeof s);
  printf("%d %d %d %d %d %d\n", (int)sizeof s.a, (int)sizeof s.a[0], (int)sizeof s.b, (int)sizeof s.b[0], (int)sizeof s.c, (int)sizeof s.c[0]);
  for (int i = 0; i < n; i++) for (int j = 0; j < 3; j++) s.a[i][j] = i * 10 + j;
  for (int i = 0; i < 3; i++) for (int j = 0; j < n; j++) s.b[i][j] = i * 100 + j;
  for (int i = 0; i < n; i++) for (int j = 0; j < m; j++) s.c[i][j] = i * 8 + j;
  s.k = 1; s.z = -1;
  int t = 0;
  for (int i = 0; i < n; i++) for (int j = 0; j < 3; j++) t = t * 7 + s.a[i][j] + s.b[j][i];
  for (int i = 0; i < n; i++) for (int j = 0; j < m; j++) t = t % 100003 * 3 + s.c[i][j];
  printf("%d %d %ld at %d\n", t % 100003, s.k, s.z, OFF(s, c[n - 1][m - 1]));
}
int main(void) { f(1, 1); f(2, 3); f(3, 2); f(2, 5); return 0; }
