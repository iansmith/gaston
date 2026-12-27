// Bounds of other types and forms: char, _Bool, enum, unsigned long, __int128, a const object, a call, a conditional, a statement expression, sizeof.
#include <stdio.h>
#include <string.h>
static int g(int x) { return x + 1; }
static void f(int n) {
  char c = n; _Bool b = n; enum E { P, Q, R } e = R; unsigned long ul = n; __int128 w = n; const int k = 6;
  struct S { char a[c], b[b], c[e], d[ul], e[w], f[k], g[g(n)], h[n > 2 ? n : 9], i[({ int z = n; z * 2; })], j[sizeof(int[n])]; } s;
  printf("%d %d %d %d %d %d %d %d %d %d: %d\n", (int)sizeof s.a, (int)sizeof s.b, (int)sizeof s.c, (int)sizeof s.d, (int)sizeof s.e,
         (int)sizeof s.f, (int)sizeof s.g, (int)sizeof s.h, (int)sizeof s.i, (int)sizeof s.j, (int)sizeof s);
}
int main(void) { f(2); f(5); return 0; }
