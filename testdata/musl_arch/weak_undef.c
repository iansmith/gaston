/* An undefined weak object resolves to address 0 instead of failing the link. */
#include "util.h"

__attribute__((weak)) extern long maybe_absent[];

void _start_c(long *p)
{
	check("weak undefined", (long)maybe_absent, 0);
	finish();
}
