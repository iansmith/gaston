// An enumeration and _Static_assert inside the structure; the bound uses the enumerator and an element of another object.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct A { enum { Q = 3 } e; char a[n + Q]; _Static_assert(Q == 3, "Q"); short k; } a = { };
  a.k = n; a.a[0] = 2;
  struct B { char b[a.k + a.a[0]]; } b;
  printf("%d %d\n", (int)sizeof a, (int)sizeof b);
}
int main(void) { f(1); f(6); return 0; }
