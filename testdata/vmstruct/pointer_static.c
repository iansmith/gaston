// A static pointer to such a structure is allowed: the type is that of the call at hand.
#include <stdio.h>
#include <string.h>
static int f(int n, void *q) {
  struct S { char a[n]; char k; };
  static struct S *p;
  if (q) p = q;
  return p->k * 100 + (int)sizeof *p;
}
int main(void) {
  char m[8] = { 1, 2, 3, 4, 5, 6, 7, 8 };
  printf("%d ", f(2, m)); printf("%d ", f(5, 0)); printf("%d\n", f(1, 0));
  return 0;
}
