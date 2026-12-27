// A structure of run-time size defined inside the bound of another.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct S { char a[sizeof(struct Q { char b[n]; short h; })]; char c; } s;
  struct Q q;
  printf("%d %d\n", (int)sizeof s, (int)sizeof q);
}
int main(void) { f(1); f(4); f(5); return 0; }
