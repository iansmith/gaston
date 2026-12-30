/* The other half of tls_main.c: it defines thread-local variables that
   tls_main.c uses, and uses those that tls_main.c defines. */
extern __thread int counter;
extern __thread long zeroed;

__thread int other_count;
__thread long other_array[4] = { 1, 2, 3 };
__thread double other_real = 0.25;
static __thread int bumps = -1; /* tls_main.c has no variable of this name */

int other_bump(int by)
{
	counter += by;
	other_count += by * 2;
	bumps += 1;
	return counter;
}

long other_sum(void)
{
	long sum = bumps;
	int i;
	for (i = 0; i < 4; i++)
		sum += other_array[i];
	return sum;
}

int *other_address(void) { return &counter; }
long other_main_zeroed(void) { return zeroed; }
