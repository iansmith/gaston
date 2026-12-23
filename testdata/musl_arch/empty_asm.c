/* An asm statement with an empty template changes no operand and evaluates
 * each one once. Compiled with -strict-asm. */
#include "util.h"

struct cell { int v; int pad; };

static int calls;
static int bump(int v) { calls++; return v; }

static double barrier(double x)
{
	__asm__ __volatile__ ("" : "+w"(x));
	return x;
}

void _start_c(long *sp)
{
	int x = 7;
	double d = barrier(-0.0);
	struct cell c[3];
	struct cell *p = c;
	int i;
	for (i = 0; i < 3; i++) c[i].v = 10 + i;

	__asm__ ("" : "+r"(x) : : "memory");
	check("value kept", x, 7);
	__asm__ ("" : "+r"((p++)->v) : "r"(bump(1)), "r"(bump(2)));
	check("output evaluated once", p == &c[1], 1);
	check("inputs evaluated once", calls, 2);
	check("memory kept", c[0].v * 10000 + c[1].v * 100 + c[2].v, 101112);
	check("negative zero kept", 1 / d < 0, 1);
	if (x == 0) __asm__ ("" : : "r"(bump(3)));
	check("statement is conditional", calls, 2);
	finish();
}
