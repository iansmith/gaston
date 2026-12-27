// The cleanup attribute on such an object: the function has its address, at each way out.
#include <stdio.h>
#include <string.h>
static void done(void *p) { printf("[%d]", *(int *)p); }
static int f(int n) {
  for (int i = 1; i < 4; i++) {
    struct S { int k; char a[i * n]; } s __attribute__((cleanup(done)));
    s.k = i;
    if (i == 2) continue;
    if (i == 3) return 5;
  }
  return 0;
}
int main(void) { printf(" %d\n", f(3)); return 0; }
