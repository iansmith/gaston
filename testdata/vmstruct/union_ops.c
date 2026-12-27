// Unions: assignment, a member structure of run-time size.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  union U { int i; char a[n]; struct { char x[n]; char y; } s; } u, v, w;
  memset(&u, 0, sizeof u);
  u.s.y = 5; u.s.x[0] = 1; v = u;
  w.i = 0x01010101;
  printf("%d %d %d %x\n", (int)sizeof u, v.s.y, v.a[0], w.i);
}
int main(void) { f(1); f(4); f(8); f(11); return 0; }
