// An empty structure and an array of constant bound zero in front of and behind the array.
#include <stdio.h>
#include <string.h>
#define OFF(s, m) ((int)((char *)&(s).m - (char *)&(s)))
static void f(int n) {
  struct S { struct {} e; char a[n]; struct {} g; int z[0]; char c; } s;
  printf("%d %d %d %d %d size %d\n", OFF(s, e), OFF(s, a), OFF(s, g), OFF(s, z), OFF(s, c), (int)sizeof s);
}
int main(void) { for (int n = 1; n < 6; n++) f(n); return 0; }
