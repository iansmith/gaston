/* Thread-local objects of this file and of another, whichever model the code
 * uses and whoever compiled it. */
#include <stdio.h>
__thread int one = 1;
static __thread long many[3000] = {7};
extern __thread int two;
extern __thread char last;
int other(int, int *);
int main(void)
{
	int *p = &one;
	many[2999] = 5;
	printf("%d %d %ld %ld %d\n", *p, two, many[0], many[2999], last);
	two += 40;
	/* An argument waits in its register while the address is computed. */
	printf("%d\n", other(two, &one));
	printf("%d %d\n", one, last);
	return 0;
}
