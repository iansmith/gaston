// A tag of file scope hidden in the block.
#include <stdio.h>
#include <string.h>
struct S { long x[4]; };
static void f(int n) {
  printf("%d ", (int)sizeof(struct S));
  struct S { char a[n]; };
  printf("%d ", (int)sizeof(struct S));
}
int main(void) { f(1); f(3); printf("%d\n", (int)sizeof(struct S)); return 0; }
