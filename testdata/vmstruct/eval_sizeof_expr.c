// sizeof of an expression of structure type of run-time size: is the operand evaluated? And of its members?
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct S { char a[n]; int k; char b[4]; } s[4], *p = s;
  int i = 0;
  printf("%d ", (int)sizeof(*p++)); printf("p %d\n", (int)(p - s));
  printf("%d ", (int)sizeof(s[i++])); printf("i %d\n", i);
  printf("%d ", (int)sizeof(s[i++].a)); printf("i %d\n", i);
  printf("%d ", (int)sizeof(s[i++].k)); printf("i %d\n", i);
  printf("%d ", (int)sizeof(s[i++].b)); printf("i %d\n", i);
  printf("%d ", (int)sizeof(s[0].a[i++])); printf("i %d\n", i);
  printf("%d ", (int)sizeof(&s[i++])); printf("i %d\n", i);
  printf("%d ", (int)_Alignof(s[i++])); printf("i %d\n", i);
}
int main(void) { f(3); return 0; }
