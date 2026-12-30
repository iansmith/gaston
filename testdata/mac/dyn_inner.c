/* libdyninner of dyn.h: a variable, a thread-local variable, a constructor
   and a destructor. */
#include "dyn.h"

int inner_count;
__thread int inner_tls = 40;

static char order[16];
static int noted;

void inner_note(char c)
{
	if (noted < 15)
		order[noted++] = c;
}

const char *inner_order(void) { return order; }

__attribute__((constructor)) static void inner_setup(void)
{
	inner_count++;
	inner_note('i');
}

__attribute__((destructor)) static void inner_done(void) { printf("inner: done\n"); }

int inner_add(int a, int b) { return a + b; }
int inner_bump(void) { return inner_tls += 2; }
int *inner_tls_address(void) { return &inner_tls; }
