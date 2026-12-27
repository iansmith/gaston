// The bound is evaluated though only the tag is declared, or only a pointer or a typedef.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct S { int a[n++]; };
  printf("%d ", n);
  typedef struct { int a[n++]; } T;
  printf("%d ", n);
  struct Q { int a[n++]; } *p;
  printf("%d ", n);
  struct { int a[n++]; };
  printf("%d ", n);
  p = 0;
  printf("%d %d %d\n", (int)sizeof(struct S), (int)sizeof(T), (int)sizeof *p);
}
int main(void) { f(2); return 0; }
