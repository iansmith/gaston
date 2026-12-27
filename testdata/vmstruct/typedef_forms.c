// Typedef names of such structures: an unnamed structure, an array of it, a pointer to it, used later and in inner scopes.
#include <stdio.h>
#include <string.h>
static void f(int n) {
  typedef struct { char a[n]; short k; } B;
  typedef B C[3];
  typedef B *P;
  n += 50;
  B b; C c; P p = c;
  {
    B d; C e;
    d.k = 1; e[2].k = 2; b.k = 3; c[1].k = 4;
    printf("%d %d %d %d ", (int)sizeof d, (int)sizeof e, (int)sizeof(B), (int)sizeof(C));
    b = d; c[0] = e[2];
  }
  printf("%d %d %d %d\n", b.k, p[0].k, p[1].k, (int)sizeof *p);
}
int main(void) { f(1); f(2); f(3); return 0; }
