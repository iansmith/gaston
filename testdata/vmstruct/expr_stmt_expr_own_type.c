// A statement expression whose value has a type declared inside it.
#include <stdio.h>
#include <string.h>
static int f(int n) { return ({ struct A { int a[n]; int k; } a; a.k = n; a; }).k; }
int main(void) { printf("%d %d\n", f(1), f(6)); return 0; }
