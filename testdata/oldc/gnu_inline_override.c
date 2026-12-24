/* GNU C90: a definition that is "extern inline" is there to be inlined and
   defines nothing. Another declaration of the name may take its place: a
   definition for every file, or a static declaration, which makes the name
   another function of this file from there on. gcc builds this with
   -fgnu89-inline. Without optimization, as here, the calls before the second
   definition are calls of it; gcc may inline the first one when it optimizes,
   which is why the two are meant to do the same. */
#include <stdio.h>

extern inline int twice(int x) { return 2 * x; }
extern inline int limit(void) { return 10; }
extern inline int shown(int x) { return -x; }

int early(void) { return twice(4) + limit() + shown(1); }

static int twice(int x) { return x + x + 1; }
int limit(void) { return 20; }
static inline int shown(int);
static inline int shown(int x) { return x + 100; }

int main(void)
{
	int (*f)(int) = twice;

	printf("%d %d %d %d %d\n", early(), twice(1), limit(), shown(1), f(5));
	return 0;
}
