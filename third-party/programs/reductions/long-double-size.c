// gaston: same-as-gcc; gcc: "16 113 1"
// Until musl was built with a binary128 long double, gaston printed "8 53 0"
// with the flags of muslsrc.UserFlags, -mlong-double-64 among them. TinyCC built
// that way said "can't cross compile long double constants" for every long
// double constant, since its target's long double has 16 bytes and its own had
// 8, so it could not compile itself.
#include <float.h>
#include <stdio.h>

int main(void)
{
	printf("%d %d %d\n", (int)sizeof(long double), LDBL_MANT_DIG, sizeof(long double) == 16);
	return 0;
}
