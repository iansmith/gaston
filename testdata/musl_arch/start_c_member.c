/* Linked from an archive: only the linker's _start shim refers to _start_c. */
#include "util.h"

void _start_c(long *p)
{
	put("from archive\n");
	finish();
}
