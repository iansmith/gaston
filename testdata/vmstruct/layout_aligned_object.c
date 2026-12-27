// aligned on the object: address aligned, size unchanged.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct S { char a[n]; };
  struct S s __attribute__((aligned(128)));
  _Alignas(32) struct S t;
  char pad[n];
  struct S u __attribute__((aligned(256)));
  pad[0] = 0; s.a[0] = t.a[0] = u.a[0] = 0;
  printf("%d %d %d %d %d %d\n", (int)sizeof s, (int)sizeof u, (int)((unsigned long)&s % 128), (int)((unsigned long)&t % 32), (int)((unsigned long)&u % 256), pad[0]);
}
int main(void) { f(1); f(17); f(100); f(300); return 0; }
