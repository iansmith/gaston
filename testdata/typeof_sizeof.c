/* sizeof and _Alignof of a type spelled with typeof. */
#include <stdio.h>

struct s { char c; long l; };
static struct s v;
static short grid[3][5];
static int calls;
static long f(void) { calls++; return 1; }
typedef __typeof__(v) sv;
typedef __typeof__(grid) gv;
typedef __typeof__(f()) fv;
typedef short a8 __attribute__((aligned(8)));
static a8 w;

#define SHOW(T) printf(#T " %d %d\n", (int)sizeof(T), (int)_Alignof(T))

int main(void)
{
	int n = 7;
	char a[n];
	int bound[sizeof(__typeof__(v.c)) + 2];
	SHOW(__typeof__(v)); SHOW(sv); SHOW(gv); SHOW(fv);
	SHOW(__typeof__(v) *); SHOW(__typeof__(v)[3]); SHOW(__typeof__(grid[0]));
	SHOW(__typeof__(w)); SHOW(__typeof__(int[4])); SHOW(__typeof__('a')); SHOW(__typeof__(1 + 1L));
	printf("%d %d\n", (int)sizeof(__typeof__(a)), (int)sizeof bound);
	printf("%d\n", calls);
	return 0;
}
