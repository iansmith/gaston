// Members declared together: "int a, b[n], c[n];" (920501-16).
#include <stdio.h>
#include <string.h>
#define OFF(s, m) ((int)((char *)&(s).m - (char *)&(s)))
static void f(int n) {
  struct z { char a, b[n], *p, c[n], d; } s;
  printf("%d %d %d %d %d\n", OFF(s, b), OFF(s, p), OFF(s, c), OFF(s, d), (int)sizeof(struct z));
}
int main(void) { f(1); f(7); f(8); f(20); return 0; }
