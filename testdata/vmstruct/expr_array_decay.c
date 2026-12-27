// The array member decays: pointers to elements, rows, the whole array; array functions.
#include <stdio.h>
#include <string.h>
static int sum(int n, int *p) { int t = 0; while (n--) t += *p++; return t; }
static void f(int n) {
  struct S { char k; int a[n]; int b[2][n]; } s, *p = &s;
  for (int i = 0; i < n; i++) { p->a[i] = i; s.b[0][i] = i * 2; *(p->b[1] + i) = i * 3; }
  int (*w)[n] = &s.a, (*r)[n] = s.b;
  printf("%d %d %d %d %d %d\n", sum(n, s.a), sum(n, *w), sum(n, r[1]), sum(n, *(s.b + 1)), (int)(&s.a[n] - s.a), (int)((char *)(r + 1) - (char *)r));
}
int main(void) { f(1); f(3); f(8); return 0; }
