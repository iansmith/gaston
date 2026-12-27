// Elements of a vector type.
#include <stdio.h>
#include <string.h>
typedef int v4 __attribute__((vector_size(16)));
static void f(int n) { struct S { char c; v4 a[n]; char d; } s; s.a[n - 1] = (v4){ 1, 2, 3, 4 }; s.d = 5; printf("%d %d %d\n", s.a[n - 1][2], s.d, (int)sizeof s); }
int main(void) { f(1); f(3); return 0; }
