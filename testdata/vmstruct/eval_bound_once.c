// The bound is evaluated once, where the structure is declared; n may change afterwards (20041218-2).
#include <stdio.h>
#include <string.h>
static int calls;
static int next(int n) { calls++; return n; }
static void f(int n) {
  struct S { int a[next(n)]; char c; };
  n += 10;
  struct S s, t[2];
  printf("%d %d %d calls %d\n", (int)sizeof(struct S), (int)sizeof s, (int)sizeof t, calls);
  n = 0;
  struct S *p = &s;
  printf("%d %d calls %d\n", (int)sizeof *p, (int)((char *)&s.c - (char *)&s), calls);
}
int main(void) { f(3); f(5); return 0; }
