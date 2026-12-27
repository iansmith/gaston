// A switch with such objects in the braces of a case; the tag alone may be jumped over.
#include <stdio.h>
#include <string.h>
static int f(int n) {
  struct S { char a[n]; int k; };
  switch (n) {
  case 1: { struct S s; s.k = 5; return s.k + (int)sizeof s; }
  case 2: { struct T { short a[n]; char z; } t[n]; t[1].z = 6; return t[1].z + (int)sizeof t; }
  default: ;
    int k = (int)sizeof(struct S);
    return k;
  }
}
int main(void) { printf("%d %d %d\n", f(1), f(2), f(9)); return 0; }
