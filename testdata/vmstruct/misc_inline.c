// Inlined functions with such objects.
#include <stdio.h>
#include <string.h>
static inline __attribute__((always_inline)) int g(int n, int k) { struct S { int a[n]; int k; } s; s.k = k; s.a[n - 1] = 1; return s.k + (int)sizeof s; }
int main(void) { int t = 0; for (int i = 1; i < 2000; i++) t += g(i, 3) + g(2, i); printf("%d\n", t); return 0; }
