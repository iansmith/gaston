// A pointer to such a structure as a parameter: the type is declared in the parameter list, the bound a parameter in front of it.
#include <stdio.h>
#include <string.h>
static int get(int n, struct S { char a[n]; int k; } *p, int i) { return p[i].k * 1000 + p[i].a[n - 1] + (int)sizeof *p; }
static int post(int n, struct { char a[n++]; short k; } *p) { return n * 100 + (int)sizeof *p; }
int main(void) {
  for (int n = 1; n < 7; n++) {
    struct S { char a[n]; int k; } s[3];
    for (int i = 0; i < 3; i++) { memset(s[i].a, i + 1, n); s[i].k = i + 5; }
    printf("%d %d %d\n", get(n, (void *)s, 0), get(n, (void *)s, 2), post(n, (void *)s));
  }
  return 0;
}
