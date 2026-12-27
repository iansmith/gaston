// Bound zero (undefined in ISO C; gcc gives a member of size 0).
#include <stdio.h>
#include <string.h>
#define OFF(s, m) ((int)((char *)&(s).m - (char *)&(s)))
static void f(int n) {
  struct S { char c; int a[n]; } s;
  struct T { int a[n]; } t;
  struct U { char c; long a[n]; char d; } u;
  union V { int a[n]; char c; } v;
  struct W { char x[n]; int b : 3; int c; } w;
  struct T arr[3];
  printf("%d %d %d %d %d %d\n", (int)sizeof s, (int)sizeof t, (int)sizeof u, (int)sizeof v, (int)sizeof w, (int)sizeof arr);
  printf("%d %d %d %d %d\n", OFF(s, a), OFF(u, a), OFF(u, d), OFF(w, c), (int)_Alignof(struct T));
  struct T t2;
  t2 = t;
  s.c = 1; u.d = 2; v.c = 3; w.b = 1; w.c = 4;
  printf("%d %d %d %d %d %d\n", s.c, u.d, v.c, w.b, w.c, (int)sizeof t2);
}
int main(void) { f(0); f(2); return 0; }
