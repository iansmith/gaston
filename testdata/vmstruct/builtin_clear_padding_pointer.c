// __builtin_clear_padding takes a fixed structure with a pointer to an array of run-time bound.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct A { char c; int (*k)[n]; } a;
  memset(&a, 0xff, sizeof a); a.c = 1; a.k = 0;
  __builtin_clear_padding(&a);
  unsigned char *p = (unsigned char *)&a; int t = 0;
  for (int i = 1; i < 16; i++) t |= p[i];
  printf("%d %d\n", a.c, t);
}
int main(void) { f(3); return 0; }
