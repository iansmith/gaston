// What stays a constant: _Alignof of the type, offsetof of the array and of what is before it, sizeof of a fixed member.
#include <stdio.h>
#include <string.h>
static int f(int n, int k) {
  struct S { char a; int x[n]; int y[3]; char b; } s;
  _Static_assert(_Alignof(struct S) == 4, "");
  _Static_assert(__alignof__(s) == 4, "");
  _Static_assert(__builtin_offsetof(struct S, x) == 4, "");
  _Static_assert(sizeof(s.y) == 12, "");
  _Static_assert(sizeof(((struct S *)0)->b) == 1, "");
  enum { K = sizeof(s.y), L = __builtin_offsetof(struct S, x) };
  switch (k) { case __builtin_offsetof(struct S, x): return K; case K: return L; }
  return -1;
}
int main(void) { printf("%d %d %d\n", f(3, 4), f(3, 12), f(3, 5)); return 0; }
