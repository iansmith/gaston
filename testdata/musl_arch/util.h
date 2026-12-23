/* Shared helpers for the freestanding musl-mode tests: no libc, output goes
 * through the linker-emitted __syscallN primitives. */
#include <stdint.h>
#include "syscall_arch.h"

#define SYS_write 64
#define SYS_exit_group 94

static long str_len(const char *s)
{
	long n = 0;
	while (s[n]) n++;
	return n;
}

static void put(const char *s)
{
	__syscall3(SYS_write, 1, (long)s, str_len(s));
}

static void put_long(long v)
{
	char buf[24];
	int i = 23;
	unsigned long u = v < 0 ? -(unsigned long)v : (unsigned long)v;
	buf[i] = 0;
	do {
		buf[--i] = '0' + (int)(u % 10);
		u /= 10;
	} while (u);
	if (v < 0) buf[--i] = '-';
	put(buf + i);
}

static int failures;

static void check(const char *what, long got, long want)
{
	put(what);
	if (got == want) {
		put(" ok\n");
		return;
	}
	put(" FAIL got ");
	put_long(got);
	put(" want ");
	put_long(want);
	put("\n");
	failures++;
}

static void finish(void)
{
	__syscall1(SYS_exit_group, failures ? 1 : 0);
}
