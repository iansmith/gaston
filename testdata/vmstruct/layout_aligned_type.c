// aligned on the type: the size is rounded up at run time; the object has the alignment.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct S { char a[n]; } __attribute__((aligned(16))) s, t[2];
  struct T { char a[n]; short h; } __attribute__((aligned(64))) u;
  printf("%d: %d %d %d align %d %d ok %d %d %d\n", n, (int)sizeof s, (int)sizeof t, (int)sizeof u, (int)_Alignof(struct S), (int)_Alignof(struct T),
         (int)((unsigned long)&s % 16), (int)((unsigned long)&t[1] % 16), (int)((unsigned long)&u % 64));
}
int main(void) { for (int n = 1; n < 80; n += 5) f(n); return 0; }
