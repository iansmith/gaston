/* An alias of an object without an initializer is that object. */
#include <stdio.h>

int target;
extern int weak_alias __attribute__((weak, alias("target")));
extern int strong_alias __attribute__((alias("target")));
extern int chained __attribute__((alias("strong_alias")));
static long hidden[2];
extern long hidden_alias[2] __attribute__((alias("hidden")));

int main(void)
{
	target = 5;
	hidden[1] = 6;
	printf("%d %d %d %ld\n", weak_alias, strong_alias, chained, hidden_alias[1]);
	weak_alias = 7;
	hidden_alias[1]++;
	printf("%d %ld\n", target, hidden[1]);
	return 0;
}
