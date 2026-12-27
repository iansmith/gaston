// The tag in the same and in inner scopes; shadowed by another structure of the same name.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  struct S { char a[n]; char k; } s;
  s.k = 1;
  {
    struct S t;
    t = s;
    printf("%d %d ", (int)sizeof t, t.k);
    struct S { int a[n + 1]; } u;
    printf("%d %d ", (int)sizeof u, (int)sizeof(struct S));
    { struct S v; v.a[n] = 6; printf("%d %d ", (int)sizeof v, v.a[n]); }
    if (n) { struct S { long x; }; printf("%d ", (int)sizeof(struct S)); }
  }
  struct S w;
  w = s;
  printf("%d %d\n", (int)sizeof w, w.k);
}
int main(void) { f(1); f(4); return 0; }
