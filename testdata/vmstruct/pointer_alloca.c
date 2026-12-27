// Memory from alloca and malloc through such a pointer.
#include <stdio.h>
#include <string.h>
#include <stdlib.h>
static void f(int n) {
  struct S { int k; long a[n]; int z; } *p = __builtin_alloca(sizeof *p), *q = malloc(sizeof(struct S));
  p->k = 1; p->z = 2;
  for (int i = 0; i < n; i++) p->a[i] = i * 100L;
  *q = *p;
  printf("%d %ld %d\n", q->k, q->a[n - 1], q->z);
  free(q);
}
int main(void) { f(1); f(6); return 0; }
