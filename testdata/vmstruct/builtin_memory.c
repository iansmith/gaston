// memcpy, memset, memmove, memcmp with sizeof of the object.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct S { char a[n]; int k; } s, t;
  memset(&s, 7, sizeof s); memcpy(&t, &s, sizeof t);
  __builtin_memmove(&s, &t, sizeof(struct S));
  int c = memcmp(&s, &t, sizeof s);
  t.k++;
  printf("%d %d %x %d\n", c, memcmp(&s, &t, sizeof s) != 0, s.k, t.a[n - 1]);
}
int main(void) { f(1); f(8); return 0; }
