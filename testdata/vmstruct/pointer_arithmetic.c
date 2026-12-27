// Pointer arithmetic, subtraction, comparison, increment and indexing scale by the run-time size.
#include <stdio.h>
#include <string.h>
#include <stdlib.h>
static void f(int n) {
  struct S { char a[n]; int k; } *p = malloc(8 * sizeof *p), *q = p + 7, *r = p;
  for (int i = 0; i < 8; i++) p[i].k = i;
  r++; ++r; r += 3; r--; r -= 1; r = 2 + r;
  printf("%d %d %d %d %d %d ", (int)(q - p), (int)(p - q), r->k, q[-2].k, (*(q - 1)).k, (int)(&p[5] - &p[2]));
  printf("%d %d %d %d\n", q > p, r == p + 5, (int)((char *)(p + 1) - (char *)p), r++->k + (*++r).k);
  struct S (*w)[2] = (struct S (*)[2])p;
  printf("%d %d %d\n", w[3][1].k, (*(w + 1))->k, (int)((struct S (*)[2])(p + 6) - w));
  free(p);
}
int main(void) { for (int n = 1; n < 10; n += 2) f(n); return 0; }
