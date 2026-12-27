// Side effects in the bounds: in the order of the members, once.
#include <stdio.h>
#include <string.h>
static int log_(int c, int v) { printf("%c", c); return v; }
static void f(int n) {
  struct S { int a[n++]; char b[n++]; struct { short c[n++]; } d; } s;
  printf("%d %d %d %d n=%d\n", (int)sizeof s.a, (int)sizeof s.b, (int)sizeof s.d, (int)sizeof s, n);
  struct T { char a[log_('a', 1)], b[log_('b', 2)]; struct { char c[log_('c', 3)][log_('d', 4)]; } in; char e[log_('e', 5)]; } t, u;
  printf(" %d %d\n", (int)sizeof t, (int)sizeof u);
}
int main(void) { f(1); f(4); return 0; }
