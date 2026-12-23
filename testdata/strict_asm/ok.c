/* Strict mode accepts this: the only asm is in a macro nothing uses. */
#define TRAP() __asm__ __volatile__ ("brk 0")
#include "clean.h"

int f(int x)
{
	register int y = x;
	volatile int v = y;
	int __volatile__ w = v;
	return twice(w);
}
