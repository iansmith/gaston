// A flexible array member, and one of bound zero, behind an array of run-time size.
#include <stdio.h>
#include <string.h>
#define OFF(s, m) ((int)((char *)s->m - (char *)s))
#include <stdlib.h>
static void f(int n) {
  struct S { char a[n]; int fam[]; };
  struct Z { char a[n]; short z[0]; };
  struct S *s = malloc(sizeof *s + 3 * sizeof(int));
  struct Z *z = malloc(sizeof *z + 3 * sizeof(short));
  for (int i = 0; i < 3; i++) { s->fam[i] = i + 1; z->z[i] = i + 5; }
  memset(s->a, 7, n);
  printf("%d %d %d %d: %d %d %d %d\n", (int)sizeof *s, OFF(s, fam), (int)sizeof *z, OFF(z, z), s->fam[0], s->fam[2], z->z[2], s->a[n - 1]);
  free(s); free(z);
}
int main(void) { for (int n = 1; n < 9; n++) f(n); return 0; }
