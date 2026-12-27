// Assignment operators and increments of bit-fields behind an array of run-time size.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct S { char x[n]; int b : 5; unsigned c : 11; long d : 40; } s, *p = &s;
  memset(&s, 0, sizeof s);
  s.b = 7; s.c = 2000; s.d = -5;
  s.b += 4; p->c++; p->d *= 1000; s.b -= 20; --p->b; s.c ^= 0x3f;
  int r = (s.b = 12) + s.c--;
  printf("%d %d %d %ld %d\n", s.b, s.c, r, (long)s.d, p->b++);
  for (int i = 0; i < n; i++) if (s.x[i]) printf("overwritten %d\n", i);
}
int main(void) { for (int n = 1; n < 10; n++) f(n); return 0; }
