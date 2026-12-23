#include "clean.h"

int f(int x)
{
	if (x) {
		__asm__ __volatile__ (
			"add %w0, %w0, #1 ; (\")"
			: "+r"(x) : : "cc");
	}
	asm("nop");
	return x;
}
