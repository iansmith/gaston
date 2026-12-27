// Atomic builtins on a member behind the array.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct A { char a[n]; int k; } a;
  a.k = 1;
  int r = __sync_fetch_and_add(&a.k, 4); r = r * 10 + __atomic_add_fetch(&a.k, 1, __ATOMIC_SEQ_CST);
  printf("%d %d\n", r, __atomic_load_n(&a.k, __ATOMIC_ACQUIRE));
}
int main(void) { f(1); f(5); return 0; }
