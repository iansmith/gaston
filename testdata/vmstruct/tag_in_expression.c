// A tag declared inside sizeof, a cast and a condition, used later in the block.
#include <stdio.h>
#include <string.h>
static int f(int n) {
  int a = (int)sizeof(struct A { char a[n]; });
  n += 20;
  struct A x[2];
  if (sizeof(struct B { short b[n]; }) > 50) { struct B y; a = a * 100 + (int)sizeof y; }
  return a * 100 + (int)sizeof x;
}
int main(void) { printf("%d %d %d\n", f(1), f(3), f(8)); return 0; }
