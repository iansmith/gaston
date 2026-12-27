// Casts between such pointers, void *, char * and integers; a structure laid over plain memory.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  _Alignas(16) unsigned char m[128];
  for (int i = 0; i < 128; i++) m[i] = i;
  struct S { char a[n]; short k; };
  void *v = m;
  struct S *p = v, *q = (struct S *)(m + 2 * sizeof(struct S));
  unsigned long u = (unsigned long)(p + 3) - (unsigned long)p;
  printf("%d %d %d %x %x\n", (int)(q - p), (int)u, q->a[0], q->k, ((struct { char z; char b[n]; char y; } *)v)->y);
}
int main(void) { for (int n = 1; n < 6; n++) f(n); return 0; }
