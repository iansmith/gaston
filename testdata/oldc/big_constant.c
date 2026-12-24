/* A constant that 64 bits do not hold: a table written for a wider machine,
   or code that this machine never runs. gcc warns ("integer constant is too
   large for its type") and goes on with the low 64 bits, typed as any other
   constant of that value. */
#include <stdio.h>

#define T(x) _Generic(x, int: "int", unsigned: "unsigned", long: "long", \
	unsigned long: "unsigned long", long long: "long long", \
	unsigned long long: "unsigned long long", default: "other")

static unsigned long long table[] = {
	0x10000000000000001, 18446744073709551617, 01000000000000000000007,
	0x1ffffffffffffffffu, 99999999999999999999ull, 18446744073709551616L,
	340282366920938463463374607431768211457,
};

int main(void)
{
	int i;

	for (i = 0; i < (int)(sizeof table / sizeof table[0]); i++)
		printf("%llx\n", table[i]);
	printf("%s %s %s\n", T(18446744073709551616), T(0x10000000000000001), T(18446744073709551617u));
	printf("%s %s %s\n", T(0x1ffffffffffffffffu), T(18446744073709551616L), T(18446744073709551616ll));
	printf("%s %s\n", T(18446744075857035264), T(0x1ffffffffffffffff));
	if (sizeof(long) > 8)
		printf("%lu\n", (unsigned long)680564733841876926926749214863536422912ul);
#if 18446744073709551617 == 1
	puts("#if: the low 64 bits");
#endif
#if 0x18000000000000000 < 0
	puts("#if: signed");
#endif
#if 0x18000000000000000u > 0
	puts("#if: unsigned with u");
#endif
#if 0
	18446744073709551617
#endif
	return 0;
}
