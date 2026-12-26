#include "clean.h"

int f(int x)
{
	if (x) {
		__asm__ __volatile__ (
			"add %w0, %w0, #1 ; (\")"
			: "+r"(x) : : "cc");
	}
	asm("bork 0");
	__asm__ __volatile__ __inline__ ("bor" "k 0" :
		"=r"(x) : "r"(')'), "r"(")") : "cc");
	return x;
}
