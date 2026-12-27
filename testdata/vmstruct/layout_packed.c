// packed on the type: no padding, alignment 1; packed on a member.
#include <stdio.h>
#include <string.h>
#define OFF(s, m) ((int)((char *)&(s).m - (char *)&(s)))
static void f(int n) {
  struct S { char c; int a[n]; short h; long l; char e; } __attribute__((packed)) s;
  struct T { char c; int a[n] __attribute__((packed)); int i; } t;
  struct U { char x[n]; long l __attribute__((packed)); int i; } u;
  printf("%d %d %d %d size %d align %d\n", OFF(s, a), OFF(s, h), OFF(s, l), OFF(s, e), (int)sizeof s, (int)_Alignof(struct S));
  printf("%d %d size %d align %d\n", OFF(t, a), OFF(t, i), (int)sizeof t, (int)_Alignof(struct T));
  printf("%d %d size %d align %d\n", OFF(u, l), OFF(u, i), (int)sizeof u, (int)_Alignof(struct U));
  s.c = 1; s.h = 2; s.l = 3; s.e = 4;
  for (int i = 0; i < n; i++) s.a[i] = t.a[i] = i * 7;
  u.l = 0x123456789abcdefL; u.i = 5;
  printf("%d %d %d %ld %d %d %lx %d\n", s.c, s.a[n-1], s.h, s.l, s.e, t.a[n-1], u.l, u.i);
}
int main(void) { for (int n = 1; n < 6; n++) f(n); return 0; }
