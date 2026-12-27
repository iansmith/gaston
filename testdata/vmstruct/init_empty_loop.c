// "{ }" in a loop clears the object each time; so does one of a plain array of run-time bound.
#include <stdio.h>
#include <string.h>
int main(void) {
  for (int n = 1; n < 6; n++) {
    struct S { short a[n]; char c; } s = { };
    int v[n] = { };
    printf("%d %d %d ", s.a[n - 1], s.c, v[n - 1]);
    memset(&s, -1, sizeof s); memset(v, -1, sizeof v);
    printf("%d %d %d\n", s.a[n - 1], s.c, v[n - 1]);
  }
  return 0;
}
