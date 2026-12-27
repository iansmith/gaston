// Statement expressions: the value is a structure declared outside, declared inside (20070919-1); a member of it.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct S { char w[n]; short k; } a, b, p[3];
  memset(&a, 0, sizeof a); memset(p, 0, sizeof p);
  for (int i = 0; i < n; i++) a.w[i] = 'a' + i;
  a.k = 7;
  b = ({ a; });
  printf("%d %c ", b.k, b.w[n - 1]);
  b = ({ struct S t; t = a; t.k++; p[2] = t; t; });
  printf("%d %c %d ", b.k, b.w[n - 1], p[2].k);
  printf("%d ", ({ struct S t = {}; t.k = 5; t; }).k);
  printf("%d\n", (int)sizeof(({ a; })));
}
int main(void) { f(1); f(4); f(9); return 0; }
