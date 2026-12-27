// Nested structures of run-time size, by tag, inline and through a typedef; three levels.
#include <stdio.h>
#include <string.h>
#define OFF(s, m) ((int)((char *)&(s).m - (char *)&(s)))
static void f(int n) {
  struct In { char a[n]; int b; };
  typedef struct { short h[n]; char c; } T;
  struct S { char k; struct In in; struct { struct In x; char y[n]; } mid; T t; char end; } s;
  printf("%d %d %d %d %d %d %d size %d\n", OFF(s, in), OFF(s, in.b), OFF(s, mid.x.b), OFF(s, mid.y), OFF(s, t), OFF(s, t.c), OFF(s, end), (int)sizeof s);
  s.k = 1; s.in.b = 2; s.mid.x.b = 3; s.t.c = 4; s.end = 5;
  for (int i = 0; i < n; i++) { s.in.a[i] = 10 + i; s.mid.x.a[i] = 20 + i; s.mid.y[i] = 30 + i; s.t.h[i] = 40 + i; }
  printf("%d %d %d %d %d %d %d %d %d\n", s.k, s.in.a[n-1], s.in.b, s.mid.x.a[n-1], s.mid.x.b, s.mid.y[n-1], s.t.h[n-1], s.t.c, s.end);
}
int main(void) { for (int n = 1; n < 7; n++) f(n); return 0; }
