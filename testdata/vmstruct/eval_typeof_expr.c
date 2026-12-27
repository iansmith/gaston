// typeof of an expression of a variably modified type: is the operand evaluated?
#include <stdio.h>
#include <string.h>
static int calls;
static void *get(void *p) { calls++; return p; }
static void f(int n) {
  struct S { char a[n]; int k; } s[4], *p = s;
  typeof(*p++) t; printf("%d %d\n", (int)sizeof t, (int)(p - s));
  typeof(p++) q = s; printf("%d %d\n", (int)sizeof *q, (int)(p - s));
  typeof((p++)->k) k = 1; printf("%d %d\n", k, (int)(p - s));
  typeof((p++)->a) a; printf("%d %d\n", (int)sizeof a, (int)(p - s));
  typeof(*(struct S *)get(s)) u; printf("%d calls %d\n", (int)sizeof u, calls);
  printf("%d ", (int)sizeof(*(struct S *)get(s))); printf("calls %d\n", calls);
}
int main(void) { f(3); return 0; }
