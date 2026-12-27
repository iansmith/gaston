// A char array of run-time size: padding in front of each wider member after it depends on n.
#include <stdio.h>
#include <string.h>
#define OFF(s, m) ((int)((char *)&(s).m - (char *)&(s)))
static void f(int n) {
  struct S { char x[n]; char c; short h; int i; long l; long double q; char e; } s;
  printf("n=%d c=%d h=%d i=%d l=%d q=%d e=%d size=%d\n", n, OFF(s, c), OFF(s, h), OFF(s, i), OFF(s, l), OFF(s, q), OFF(s, e), (int)sizeof s);
  memset(&s, 0x55, sizeof s);
  s.c = 1; s.h = 2; s.i = 3; s.l = 4; s.q = 5.5L; s.e = 6;
  int ok = 1;
  for (int i = 0; i < n; i++) ok &= s.x[i] == 0x55;
  printf("%d %d %d %d %ld %.1Lf %d\n", ok, s.c, s.h, s.i, s.l, s.q, s.e);
}
int main(void) { for (int n = 1; n < 35; n++) f(n); return 0; }
