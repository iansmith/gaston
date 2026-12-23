/* aligned in both spellings, on members and objects. */
#include "util.h"

struct field { char c; long l __attribute__((__aligned__(32))); char d; };
char pad1;
char buf1 __attribute__((__aligned__(64))) = 1;
char pad2 = 1;
char buf2 __attribute__((aligned(64))) = 1;

void _start_c(long *sp)
{
	char pad = 1;
	char local __attribute__((__aligned__(16))) = 2;
	static struct field f; /* static: gaston rejects a local aligned above 16 */
	check("aligned member", (long)&f.l - (long)&f, 32);
	check("member after it", (long)&f.d - (long)&f, 40);
	check("size", sizeof(struct field), 64);
	check("aligned object", (long)&buf1 % 64, 0);
	check("aligned object, plain spelling", (long)&buf2 % 64, 0);
	check("aligned local", (long)&local % 16 + pad, 1);
	finish();
}
