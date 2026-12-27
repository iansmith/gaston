// Every kind of operator on members behind the array.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct S { char pad[n]; int i; double d; unsigned char c; short *p; float g; _Bool b; } s, *q = &s;
  short v[4] = { 1, 2, 3, 4 };
  s.i = 5; s.d = 1.5; s.c = 250; s.p = v; s.g = 2; s.b = 0;
  s.i += 3; s.i <<= 2; q->i--; ++q->i; s.d *= s.i; s.c += 10; s.p++; q->p += 2; s.g /= 4; s.b = s.i;
  int t = s.i++ + --q->i;
  int *ip = &s.i; *ip ^= 1;
  printf("%d %.1f %d %d %.2f %d %d %d %d\n", s.i, s.d, s.c, *s.p, s.g, s.b, t, !s.i, s.c ? 1 : 2);
}
int main(void) { for (int n = 1; n < 10; n++) f(n); return 0; }
