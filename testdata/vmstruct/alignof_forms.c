// _Alignof and __alignof__ of the type, an object, members; constants.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct S { char a[n]; long l[n]; char c; } s;
  struct T { char a[n]; } t;
  printf("%d %d %d %d %d %d %d\n", (int)_Alignof(struct S), (int)__alignof__(s), (int)__alignof__(s.a), (int)__alignof__(s.l), (int)__alignof__(s.c), (int)_Alignof(struct T), (int)__alignof__(t));
}
int main(void) { f(1); f(3); return 0; }
