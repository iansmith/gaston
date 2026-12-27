// Elements of long double: alignment 16.
#include <stdio.h>
#include <string.h>
#define OFF(s, m) ((int)((char *)&(s).m - (char *)&(s)))
static void f(int n) {
  struct S { char c; long double x[n]; char e; } s;
  printf("%d %d %d %d\n", OFF(s, x), OFF(s, e), (int)sizeof s, (int)_Alignof(struct S));
  for (int i = 0; i < n; i++) s.x[i] = i + .25L;
  long double t = 0;
  for (int i = 0; i < n; i++) t += s.x[i];
  printf("%.2Lf\n", t);
}
int main(void) { f(1); f(2); f(5); return 0; }
