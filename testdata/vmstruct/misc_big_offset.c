// An array larger than 4 GB in a type that is only measured; offsets need 64 bits.
#include <stdio.h>
#include <string.h>
#include <stddef.h>
static void f(long n) { struct S { char a[n]; int k; } *p = 0; printf("%zu %zu %zu\n", sizeof *p, offsetof(struct S, k), sizeof(struct S[3])); }
int main(void) { f(5000000001); f(1L << 40); return 0; }
