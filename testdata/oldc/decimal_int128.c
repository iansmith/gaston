/* "-9223372036854775808" is not the least long: it is the negation of a
   constant that long does not hold. From C99 on such a decimal constant must
   be signed, and gcc gives it the next signed type that it has, __int128
   (with a warning: "integer constant is so large that it is unsigned"). The
   comparisons that a program makes with it come out as written. */
#include <stdio.h>

#define T(x) _Generic(x, int: "int", long: "long", unsigned long: "unsigned long", \
	long long: "long long", unsigned long long: "unsigned long long", \
	__int128: "__int128", unsigned __int128: "unsigned __int128", default: "other")

static int fits(long long x)
{
	return x >= -9223372036854775808 && x <= 9223372036854775807;
}

int main(void)
{
	__int128 v = 9223372036854775808;
	long long least = -9223372036854775808;
	unsigned long u = 9223372036854775808;
	double d = -9223372036854775808;

	printf("%s %d %d\n", T(9223372036854775808), (int)sizeof(9223372036854775808), 9223372036854775808 > 0);
	printf("%s %d %d\n", T(-9223372036854775808), (int)sizeof(-9223372036854775808), -9223372036854775808 < 0);
	printf("%s %s %s\n", T(9223372036854775808L), T(9223372036854775808LL), T(9223372036854775808u));
	printf("%s %s %s\n", T(18446744073709551615), T(0x8000000000000000), T(9223372036854775807));
	printf("%d %d %d\n", (int)(v >> 63), (int)((v + v) >> 64), (int)(18446744073709551615 * 2 >> 64));
	printf("%d %d %d\n", -9223372036854775808 == -9223372036854775807 - 1, 18446744073709551615 == -1, fits(least) + fits(-1));
	printf("%lld %lu %g %llu\n", least, u, d, (unsigned long long)18446744073709551615);
	if (least < -9223372036854775808 || least > -9223372036854775808)
		puts("not the least");
#if 9223372036854775808 > 0 && 18446744073709551615 == -1 && !(-9223372036854775808 < 0)
	puts("#if: unsigned, as uintmax_t");
#endif
	return 0;
}
