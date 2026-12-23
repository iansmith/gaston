/* A program with a __clear_cache of its own: every call is the program's,
   the builtin's too, and the routine behind libgcc's function is still
   there for it to call. The test compares the output with that of gcc's
   program. */
#include <stdio.h>

void __aarch64_sync_cache_range(void *begin, void *end);

static int calls;
static long bytes;

void __clear_cache(void *begin, void *end)
{
	calls++;
	bytes += (char *)end - (char *)begin;
	__aarch64_sync_cache_range(begin, end);
}

int main(void)
{
	static char buf[256];
	void (*clear)(void *, void *) = __clear_cache;

	__clear_cache(buf, buf + 16);
	__builtin___clear_cache(buf + 16, buf + 100);
	clear(buf, buf + sizeof buf);
	printf("own %d %ld\n", calls, bytes);
	return 0;
}
