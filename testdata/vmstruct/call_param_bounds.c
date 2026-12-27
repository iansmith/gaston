// Parameter lists: the bound is a parameter in front, side effects in it, a tag of the list used in the body, an old-style definition.
#include <stdio.h>
#include <string.h>
static int a(int n, struct S { int x[n]; char c; } *p) { struct S t; (void)p; return (int)sizeof *p + (int)sizeof t; }
static int b(n, p) int n; struct Q { short x[n]; } *p; { return (int)sizeof *p; }
static int d(int n, struct T { char x[n++]; } *p, struct U { char x[n++]; } *q) { return n * 10000 + (int)sizeof *p * 100 + (int)sizeof *q; }
int main(void) { printf("%d %d %d\n", a(3, 0), b(5, 0), d(4, 0, 0)); return 0; }
