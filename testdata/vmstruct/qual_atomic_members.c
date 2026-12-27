// _Atomic members behind and in the array.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct S { char p[n]; _Atomic int k; _Atomic long a[n]; _Atomic char c; } s;
  s.k = 1; s.k++; s.k += 5; s.c = 3; --s.c;
  for (int i = 0; i < n; i++) { s.a[i] = i; s.a[i] *= 3; }
  printf("%d %ld %d %d\n", (int)s.k, (long)s.a[n - 1], s.c, (int)sizeof s);
}
int main(void) { f(1); f(4); return 0; }
