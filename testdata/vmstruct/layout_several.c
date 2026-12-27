// Several arrays of run-time size with different bounds and elements.
#include <stdio.h>
#include <string.h>
#define OFF(s, m) ((int)((char *)&(s).m - (char *)&(s)))
static void f(int n, int m) {
  struct S { char a[n]; short b[m]; char c[n + m]; double d[n]; char e; } s;
  printf("%d,%d: %d %d %d %d %d size %d\n", n, m, OFF(s, a), OFF(s, b), OFF(s, c), OFF(s, d), OFF(s, e), (int)sizeof s);
  for (int i = 0; i < n; i++) { s.a[i] = i; s.d[i] = i * .5; }
  for (int i = 0; i < m; i++) s.b[i] = 1000 + i;
  for (int i = 0; i < n + m; i++) s.c[i] = 50 + i;
  s.e = 'e';
  for (int i = 0; i < n; i++) printf("%d %.1f ", s.a[i], s.d[i]);
  for (int i = 0; i < m; i++) printf("%d ", s.b[i]);
  for (int i = 0; i < n + m; i++) printf("%d ", s.c[i]);
  printf("%c\n", s.e);
}
int main(void) { for (int n = 1; n < 5; n++) for (int m = 1; m < 4; m++) f(n, m); return 0; }
