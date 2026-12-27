// Offsets, alignment and size of a structure with members before and after the array.
#include <stdio.h>
#include <string.h>
#define OFF(s, m) ((int)((char *)&(s).m - (char *)&(s)))
static void f(int n) {
  struct S { char a; int x[n]; char b; } s;
  printf("n=%d x=%d b=%d size=%d align=%d\n", n, OFF(s, x), OFF(s, b), (int)sizeof s, (int)_Alignof(struct S));
  s.a = 1; s.b = 2;
  for (int i = 0; i < n; i++) s.x[i] = 100 + i;
  int t = 0;
  for (int i = 0; i < n; i++) t += s.x[i];
  printf("%d %d %d\n", s.a, s.b, t);
}
int main(void) { for (int n = 1; n < 6; n++) f(n); return 0; }
