/* time() with one answer, for a program that seeds a generator from the
   clock and prints the seed. Both builds link it in place of the C
   library's. */
#include <time.h>

time_t time(time_t *t)
{
	time_t now = 1700000000;

	if (t)
		*t = now;
	return now;
}
