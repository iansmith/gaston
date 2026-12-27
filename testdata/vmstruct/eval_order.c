// The order in which the bounds are evaluated: gcc computes the arrays of a structure at its closing
// brace, in the order of the members, for each array the last dimension first; a nested structure at its own brace,
// hence in front; the array a member points to at that member's declarator, hence in front too.
#include <stdio.h>
static int L(int c, int v) { printf("%c", c); return v; }
void f(int n) {
  int (*p)[L('a',2)][L('b',3)]; printf(" ptr2\n");

  struct { int a[L('a',2)][L('b',3)][L('c',2)]; } s1; printf(" member3\n");
  struct { int a[L('a',2)]; int b[L('b',3)]; } s2; printf(" members\n");
  struct { int a[L('a',2)], b[L('b',3)]; } s3; printf(" members 1 decl\n");
  struct { int a[L('a',2)]; struct { int b[L('b',2)]; } x; int c[L('c',3)]; } s4; printf(" nested\n");
  struct { int a[L('a',2)]; struct { int b[L('b',2)]; struct { int c[L('c',2)]; } y; int d[L('d',2)]; } x; int e[L('e',3)]; struct { int f[L('f',1)]; } z; } s5; printf(" nested2\n");
  struct { int a[L('a',2)]; struct { int b[L('b',2)]; } x[L('c',2)]; int d[L('d',3)]; } s6; printf(" array of nested\n");
  struct { int a[L('a',2)]; int (*q)[L('b',2)]; int d[L('d',3)]; } s7; printf(" with pointer\n");
  struct { int (*q)[L('a',2)][L('b',2)]; int k; } s8; printf(" pointer only\n");
  union { int a[L('a',2)]; int b[L('b',3)]; } u; printf(" union\n");
  struct { struct { int b[L('a',2)]; }; int c[L('b',3)]; struct { int b2[L('c',2)]; }; } s9; printf(" anon\n");
  struct A { int a[L('a',2)]; } x1[L('b',2)], x2[L('c',2)]; printf(" objects arrays\n");
  struct B { int a[L('a',2)]; struct C { int c[L('b',2)]; } *p; int d[L('c',2)]; } y; printf(" pointer to nested\n");
  struct { int a[sizeof(struct { int q[L('a',2)]; int r[L('b',2)]; }) + L('c',1)]; int z[L('d',1)]; } s10; printf(" in bound\n");
  printf("%d ", (int)sizeof(struct { int a[L('a',2)]; int b[L('b',3)][L('c',2)]; })); printf(" sizeof\n");
  typedef int TT[L('a',2)]; struct { TT a[L('b',2)]; TT c; int d[L('c',1)]; } s11; printf(" typedef elem\n");
  struct D { int a[L('a',2)]; } *(*q3)[L('b',2)], q4[L('c',2)][L('d',1)]; printf(" mixed\n");
}
int main(void) { f(1); return 0; }
