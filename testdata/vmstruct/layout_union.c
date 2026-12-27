// Unions: the size is the largest member's, rounded up to the alignment.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  union U { int a[n]; char c; } u;
  union V { char a[n]; int c; } v;
  union W { char a[n]; struct { char x[2 * n]; short h; } b; double d[2]; } w;
  printf("%d: %d %d %d align %d %d %d\n", n, (int)sizeof u, (int)sizeof v, (int)sizeof w, (int)_Alignof(union U), (int)_Alignof(union V), (int)_Alignof(union W));
  for (int i = 0; i < n; i++) u.a[i] = 0x01010101 * (i + 1);
  printf("%d %d", u.c, u.a[n - 1]);
  v.c = 0x02020202; v.a[0] = 9;
  printf(" %d %x %d\n", v.a[0], v.c, (void *)&w == (void *)&w.b.x);
}
int main(void) { for (int n = 1; n < 12; n++) f(n); return 0; }
