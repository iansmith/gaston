// A static structure of fixed size with a pointer to a structure of run-time size; static data that uses the constants of such a type.
#include <stdio.h>
#include <string.h>
static int f(int n, void *q) {
  struct A { int j; char a[n]; int k; };
  static struct { struct A *p; int k; } s;
  static int off = __builtin_offsetof(struct A, a), al = _Alignof(struct A);
  static struct A *v[3];
  if (q) s.p = v[1] = q;
  s.k++;
  return s.p->k * 1000 + s.k * 100 + off * 10 + al + (v[1] == s.p);
}
int main(void) { int m[4] = { 1, 2, 3, 4 }; printf("%d ", f(4, m)); printf("%d ", f(1, 0)); printf("%d\n", f(8, 0)); return 0; }
