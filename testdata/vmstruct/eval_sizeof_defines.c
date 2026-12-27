// sizeof, a cast, typeof and _Alignof that define the structure: which of them evaluate the bound.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  printf("%d ", (int)sizeof(struct { char a[n++]; })); printf("%d\n", n);
  printf("%d ", (int)sizeof(struct { char a[n++]; } *)); printf("%d\n", n);
  printf("%d ", (int)_Alignof(struct { int a[n++]; })); printf("%d\n", n);
  typeof(struct { char a[n++]; }) t; printf("%d %d\n", (int)sizeof t, n);
  void *p = (struct { char a[n++]; } *)0; printf("%d %d\n", p == 0, n);
  printf("%d ", (int)__builtin_offsetof(struct { char a[n++]; char c; }, c)); printf("%d\n", n);
}
int main(void) { f(3); return 0; }
