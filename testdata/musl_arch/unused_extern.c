/* Declaring an object without using it must not require a definition. */
#include "util.h"

extern int declared_only;
extern struct opaque declared_struct;

void _start_c(long *p)
{
	put("linked ok\n");
	finish();
}
