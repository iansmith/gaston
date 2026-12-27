// Prototypes with such types, "[*]" among them, in front of functions that take pointers.
#include <stdio.h>
#include <string.h>
int g(int n, struct S { int a[*]; } *p);
int fn3(void);
void fn4(int (*)[fn3()][fn3() + 1], struct S { int a[fn3()]; } *);
int main(void) { printf("%d\n", (int)sizeof(int (*)(int n, struct S { int a[n]; } s))); return 0; }
