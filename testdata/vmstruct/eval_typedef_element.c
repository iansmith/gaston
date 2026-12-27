// The array type comes from a typedef name: its bound was fixed there.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  typedef int T[n];
  int m = n;
  n = 100;
  struct S { char c; T a; T b[2]; } s;
  printf("%d %d %d %d\n", (int)sizeof s, (int)sizeof s.a, (int)sizeof s.b, (int)((char *)&s.b[1][m - 1] - (char *)&s));
}
int main(void) { f(2); f(3); return 0; }
