// packed with bit-fields behind the array (20040308-1, align-nest).
#include <stdio.h>
#include <string.h>
static void dump(const char *s, const void *p, int n) {
  printf("%s size %d:", s, n);
  for (int i = 0; i < n; i++) printf(" %02x", ((const unsigned char *)p)[i]);
  printf("\n");
}
static void f(int n) {
  struct A { int i[n]; unsigned b : 1; int i2; } __attribute__((packed)) __attribute__((aligned(4))) a;
  struct B { char x[n]; unsigned b : 5; unsigned c : 30; int d : 7; short h; } __attribute__((packed)) b;
  memset(&a, 0, sizeof a); a.b = 1; a.i2 = 0x01020304;
  memset(&b, 0, sizeof b); b.b = 0x1f; b.c = 0x2aaaaaaa; b.d = -2; b.h = 0x1234;
  dump("A", &a, sizeof a); dump("B", &b, sizeof b);
  printf("%d %x %d %x %x %d %x\n", a.b, a.i2, (int)_Alignof(struct A), b.b, b.c, b.d, b.h);
}
int main(void) { for (int n = 1; n < 6; n++) f(n); return 0; }
