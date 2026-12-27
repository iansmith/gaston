// Twenty members: each offset is the last one plus its size, rounded.
#include <stdio.h>
#include <string.h>
#define OFF(m) ((int)((char *)&s.m - (char *)&s))
static void f(int n) {
  struct S { char a[n]; char b; short c[n]; char d; int e[n]; char f; long g[n]; char h; short i; char j[n]; int k; char l[n][n]; double m; char o; long double p; char q[2 * n + 1]; int r; char t; } s;
  printf("%d %d %d %d %d %d %d %d %d %d %d %d %d %d %d %d %d %d %d size %d\n", OFF(a), OFF(b), OFF(c), OFF(d), OFF(e), OFF(f), OFF(g), OFF(h), OFF(i), OFF(j), OFF(k), OFF(l), OFF(m), OFF(o), OFF(p), OFF(q), OFF(r), OFF(t), OFF(q[n]), (int)sizeof s);
}
int main(void) { for (int n = 1; n < 9; n++) f(n); return 0; }
