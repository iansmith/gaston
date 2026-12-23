/* A program's own definition replaces the linker-emitted body. */
#include "util.h"

int a_ctz_64(uint64_t x) { return 1234; }
int call_ctz(void);

void _start_c(long *p)
{
	check("own a_ctz_64", call_ctz(), 1234);
	finish();
}
