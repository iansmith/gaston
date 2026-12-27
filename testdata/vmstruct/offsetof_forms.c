// __builtin_offsetof of members before, at and behind the array, of elements with an index of run time (pr41935), of nested members.
#include <stdio.h>
#include <string.h>
#include <stddef.h>
static void f(int n, int i, int j) {
  typedef int T[n];
  struct S { char c; T b[n]; struct { char x[n]; short y; } in[2]; char end; };
  printf("%d %d %d %d %d %d %d\n", (int)offsetof(struct S, c), (int)offsetof(struct S, b), (int)offsetof(struct S, b[i][j]), (int)offsetof(struct S, b[i++]),
         (int)offsetof(struct S, in[1].y), (int)offsetof(struct S, in[0].x[j]), (int)offsetof(struct S, end));
  printf("%d\n", i);
}
int main(void) { f(5, 2, 3); f(3, 1, 0); return 0; }
