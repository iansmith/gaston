// Members used after the array with one letter names, implicit int (920428-4, 920501-16).
#include <stdio.h>
#include <string.h>
x(a) { struct { int p[a], i; } l; l.i = a; return l.i + sizeof l; }
int main(void) { printf("%d\n", x(3)); return 0; }
