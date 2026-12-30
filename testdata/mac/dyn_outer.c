/* libdynouter of dyn.h: it uses libdyninner, and keeps three functions to
   itself in three ways: one is static, one is hidden, and one is left out
   of the list of what the library exports (dyn_outer.exp). */
#include "dyn.h"

long outer_table[4] = { 1, 2, 3, 4 };
int (*outer_pointer)(int, int) = inner_add;
static long *last = &outer_table[3]; /* an address of this library, in data */

static int outer_static(void) { return 3; }
__attribute__((visibility("hidden"))) int outer_hidden(void) { return 4; }
int outer_internal(void) { return 5; }

int outer_sum(void) { return outer_static() + outer_hidden() + outer_internal() + (int)*last; }
int outer_twice(int x) { return inner_add(x, x); }
int outer_tls_of_inner(void) { return inner_tls; }

struct outer_pair outer_make(long a, double b)
{
	struct outer_pair p = { a + outer_table[1], b * 2 };
	return p;
}

/* libdyninner is set up before this library, which is linked with it. */
__attribute__((constructor)) static void outer_setup(void)
{
	inner_note('o');
	outer_table[0] += inner_count * 10;
}

__attribute__((destructor)) static void outer_done(void) { printf("outer: done\n"); }
