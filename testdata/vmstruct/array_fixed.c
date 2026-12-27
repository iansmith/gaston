// Arrays of constant bound of such structures.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct S { char a[n]; short k; } s[4], (*p)[4] = &s;
  for (int i = 0; i < 4; i++) { memset(s[i].a, 'a' + i, n); s[i].k = i; }
  int t = 0;
  for (int i = 0; i < 4; i++) t = t * 10 + (*p)[i].k + (s[i].a[n - 1] - 'a');
  printf("%d %d %d %d %d\n", t, (int)sizeof s, (int)sizeof s[0], (int)(sizeof s / sizeof *s), (int)((char *)&s[3].k - (char *)s));
}
int main(void) { for (int n = 1; n < 6; n++) f(n); return 0; }
