// aligned and _Alignas on the array member and on members after it.
#include <stdio.h>
#include <string.h>
#define OFF(s, m) ((int)((char *)&(s).m - (char *)&(s)))
static void f(int n) {
  struct S { char c; char a[n] __attribute__((aligned(8))); char d; _Alignas(16) char e; char g; } s;
  struct T { char c; _Alignas(32) char a[n]; char d; } t;
  printf("%d: %d %d %d %d size %d align %d; %d %d size %d align %d\n", n, OFF(s, a), OFF(s, d), OFF(s, e), OFF(s, g), (int)sizeof s, (int)_Alignof(struct S),
         OFF(t, a), OFF(t, d), (int)sizeof t, (int)_Alignof(struct T));
  printf("%d %d\n", (int)((unsigned long)&s.e % 16), (int)((unsigned long)t.a % 32));
}
int main(void) { for (int n = 1; n < 36; n += 3) f(n); return 0; }
