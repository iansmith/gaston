// Elements of (fixed) structure type, pointer type, function pointer type, enum, _Bool, _Complex, __int128.
#include <stdio.h>
#include <string.h>
#define OFF(s, m) ((int)((char *)&(s).m - (char *)&(s)))
struct P { char c; short h; };
enum E { A, B, C };
static int one(void) { return 1; }
static int two(void) { return 2; }
static void f(int n) {
  struct S { struct P p[n]; int *q[n]; int (*fn[n])(void); enum E e[n]; _Bool b[n]; _Complex float z[n]; __int128 w[n]; char end; } s;
  printf("%d %d %d %d %d %d %d %d size %d\n", OFF(s, p), OFF(s, q), OFF(s, fn), OFF(s, e), OFF(s, b), OFF(s, z), OFF(s, w), OFF(s, end), (int)sizeof s);
  int v[8];
  for (int i = 0; i < n; i++) {
    v[i] = i * 3;
    s.p[i].c = i; s.p[i].h = 1000 + i; s.q[i] = &v[i]; s.fn[i] = i & 1 ? two : one;
    s.e[i] = i % 3; s.b[i] = i; s.z[i] = i + 2i; s.w[i] = (__int128)i << 70;
  }
  for (int i = 0; i < n; i++)
    printf("%d %d %d %d %d %d %.0f %.0f %d\n", s.p[i].c, s.p[i].h, *s.q[i], s.fn[i](), s.e[i], s.b[i], __real__ s.z[i], __imag__ s.z[i], (int)(s.w[i] >> 70));
}
int main(void) { f(1); f(2); f(5); return 0; }
