// Bit-fields in front of the array, an unnamed one, one of width zero and one on each side.
#include <stdio.h>
#include <string.h>
#define OFF(s, m) ((int)((char *)&(s).m - (char *)&(s)))
static void dump(const char *s, const void *p, int n) {
  printf("%s size %d:", s, n);
  for (int i = 0; i < n; i++) printf(" %02x", ((const unsigned char *)p)[i]);
  printf("\n");
}
static void f(int n) {
  struct A { unsigned a : 5; char x[n]; unsigned b : 5; unsigned : 3; unsigned c : 5; } a;
  struct B { int a : 3; int : 0; char x[n]; int b : 3; int : 0; char c; } b;
  struct C { unsigned a : 17; short x[n]; int : 0; } c;
  struct D { char x[n]; long : 0; char y; } d;
  memset(&a, 0, sizeof a); a.a = 0x15; a.b = 0x1f; a.c = 0x11;
  memset(&b, 0, sizeof b); b.a = 1; b.b = 2; b.c = 0x77;
  memset(&c, 0, sizeof c); c.a = 0x1ffff;
  memset(&d, 0, sizeof d); d.y = 0x66;
  printf("n=%d off %d %d %d %d %d align %d %d %d %d\n", n, OFF(a, x), OFF(b, x), OFF(b, c), OFF(c, x), OFF(d, y),
         (int)_Alignof(struct A), (int)_Alignof(struct B), (int)_Alignof(struct C), (int)_Alignof(struct D));
  dump("A", &a, sizeof a); dump("B", &b, sizeof b); dump("C", &c, sizeof c); dump("D", &d, sizeof d);
}
int main(void) { for (int n = 1; n < 10; n++) f(n); return 0; }
