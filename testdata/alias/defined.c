/* A variable that is an alias and is defined too is the alias's target. */
#include <stdio.h>

int t = 5, u = 6;
extern int before __attribute__((alias("t")));
int before;
int after;
extern int after __attribute__((alias("t")));
extern int with __attribute__((alias("t")));
int with = 1;
int first = 1;
extern int first __attribute__((alias("t")));
extern int twice __attribute__((alias("t")));
extern int twice __attribute__((alias("u")));
static int own;
static int own __attribute__((alias("t")));
extern int chain __attribute__((alias("with")));
int f(void) { return t; }
extern int g(void) __attribute__((alias("f")));
static int h(void) __attribute__((alias("g")));
extern int absent __attribute__((weak)), unused __attribute__((weak));

int main(void)
{
	t++;
	printf("%d %d %d %d %d %d %d\n", before, after, with, first, twice, own, chain);
	printf("%d %d %d %d\n", g(), h(), &before == &t && &own == &t, &absent == 0);
	chain = 9;
	printf("%d %d\n", t, own);
	return 0;
}
