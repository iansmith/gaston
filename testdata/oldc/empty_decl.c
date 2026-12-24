/* Declarations that declare nothing, left behind by edits and by macros
 * that expand to nothing, and a function defined without a return type
 * after "static". gcc warns of each and compiles the rest. */
#include <stdio.h>

int;
static int;
typedef int word;
word;
const;

struct point {
	int x;
	int; /* was: int y */
	struct tag { int unused; };
	int z;
};

struct { int never; };
static struct list { int item; };

static twice(n) int n; { return 2 * n; }
static *nothing(void) { return 0; }
static (*pick(void))(int) { return twice; }

int main(void)
{
	long;
	struct point p = { 1, 2 };
	struct list l = { 3 };
	struct tag t = { 4 };

	printf("%d %d %d %d\n", p.x, p.z, l.item, t.unused);
	printf("%d\n", (int)(sizeof(struct point) / sizeof(int)));
	printf("%d %d\n", pick()(21), nothing() == 0);
	return 0;
}
