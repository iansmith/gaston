// Bit-fields behind the array: the place inside the unit when the array ends off the alignment.
#include <stdio.h>
#include <string.h>
static void dump(const char *s, const void *p, int n) {
  printf("%s size %d:", s, n);
  for (int i = 0; i < n; i++) printf(" %02x", ((const unsigned char *)p)[i]);
  printf("\n");
}
static void f(int n) {
  struct A { char x[n]; int b : 3; unsigned c : 7; int d; } a;
  struct B { short x[n]; unsigned long b : 30, c : 4; } b;
  struct C { char x[n]; unsigned char b : 4; unsigned c : 20; unsigned d : 9; } c;
  memset(&a, 0, sizeof a); a.b = -3; a.c = 0x55; a.d = 0x11223344;
  memset(&b, 0, sizeof b); b.b = 0x25a5a5a5ul; b.c = 0xc;
  memset(&c, 0, sizeof c); c.b = 0xf; c.c = 0xabcde; c.d = 0x1ff;
  printf("n=%d %d %d %lx %d %x %x %x\n", n, a.b, a.c, (unsigned long)b.b, (int)b.c, c.b, c.c, c.d);
  dump("A", &a, sizeof a); dump("B", &b, sizeof b); dump("C", &c, sizeof c);
}
int main(void) { for (int n = 1; n < 10; n++) f(n); return 0; }
