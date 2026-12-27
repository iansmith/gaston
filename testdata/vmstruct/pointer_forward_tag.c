// "struct A;" first, then pointers, then the definition with the array: the pointers see it.
#include <stdio.h>
#include <string.h>
static int f(int n) {
  struct A;
  struct A *p;
  struct A { int a[n]; char c; } x[2];
  p = x; x[1].c = 9;
  return (int)sizeof *p * 100 + p[1].c;
}
static int g(int n) {
  struct L { char pad[n]; struct L *next; int v; } a, b, c, *p;
  a.next = &b; b.next = &c; c.next = 0; a.v = 1; b.v = 20; c.v = 300;
  int t = 0;
  for (p = &a; p; p = p->next) t += p->v;
  return t;
}
int main(void) { printf("%d %d %d %d\n", f(1), f(4), g(1), g(13)); return 0; }
