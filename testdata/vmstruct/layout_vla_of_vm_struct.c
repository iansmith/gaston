// An array of run-time bound whose elements are structures of run-time size, as a member.
#include <stdio.h>
#include <string.h>
#define OFF(s, m) ((int)((char *)&(s).m - (char *)&(s)))
static void f(int n, int m) {
  struct S { struct In { char c[m]; short h; } a[n]; int z; struct In last; } s;
  printf("%d %d %d %d size %d elem %d\n", OFF(s, a[n-1]), OFF(s, a[n-1].h), OFF(s, z), OFF(s, last.h), (int)sizeof s, (int)sizeof(struct In));
  for (int i = 0; i < n; i++) { s.a[i].h = i; for (int j = 0; j < m; j++) s.a[i].c[j] = i * 10 + j; }
  s.z = 77; s.last = s.a[n - 1];
  int t = 0;
  for (int i = 0; i < n; i++) for (int j = 0; j < m; j++) t += s.a[i].c[j] * (j + 1) + s.a[i].h;
  printf("%d %d %d %d\n", t, s.z, s.last.h, s.last.c[m - 1]);
}
int main(void) { for (int n = 1; n < 4; n++) for (int m = 1; m < 5; m++) f(n, m); return 0; }
