// A structure element type with an alignment (pr82210).
#include <stdio.h>
#include <string.h>
#define OFF(s, m) ((int)((char *)&(s).m - (char *)&(s)))
static void f(int size) {
  struct S { char k; __attribute__((aligned(16))) struct T { short c; } a[size]; int b[size]; } s;
  printf("%d %d size %d align %d elem %d\n", OFF(s, a), OFF(s, b), (int)sizeof s, (int)_Alignof(struct S), (int)sizeof s.a[0]);
  for (int i = 0; i < size; i++) s.a[i].c = 0x1234;
  for (int i = 0; i < size; i++) s.b[i] = 0;
  int ok = 1;
  for (int i = 0; i < size; i++) ok &= s.a[i].c == 0x1234 && s.b[i] == 0;
  printf("%d\n", ok);
}
int main(void) { f(1); f(3); f(15); return 0; }
