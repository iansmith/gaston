// gaston: prints "8 53 0"; gcc: "16 113 1"
// gcc prints "16 113 1". gaston, with the flags of muslsrc.UserFlags, prints
// "8 53 0": -mlong-double-64 is one of those flags, because the musl that
// gaston builds is built that way. A program that asks is told the truth, and
// one that needs the 16 bytes stops: TinyCC built by gaston says "can't cross
// compile long double constants" for every long double constant, since its
// target's long double has 16 bytes and its own has 8, so it cannot compile
// itself.
#include <float.h>
#include <stdio.h>

int main(void)
{
	printf("%d %d %d\n", (int)sizeof(long double), LDBL_MANT_DIG, sizeof(long double) == 16);
	return 0;
}
