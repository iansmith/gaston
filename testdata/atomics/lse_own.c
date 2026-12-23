/* A program that defines the flag and one of the helpers itself, as one
   that brings its own copy of libgcc's does: its definitions are the ones
   used. The flag is 0 and nothing sets it, so the other helpers run their
   exclusive sequences. */
#include <stdio.h>

_Bool __aarch64_have_lse_atomics;

static int calls;

unsigned long __aarch64_ldadd4_acq_rel(unsigned long v, unsigned *p)
{
	unsigned old = *p;
	calls++;
	*p = old + (unsigned)v + 1000; /* not what the name promises */
	return old;
}

int main(void)
{
	unsigned n = 5;
	unsigned long m = 7;
	unsigned was = __atomic_fetch_add(&n, 2, __ATOMIC_SEQ_CST);
	unsigned long before = __atomic_exchange_n(&m, 9, __ATOMIC_SEQ_CST);
	long expected = 9;
	int swapped = __atomic_compare_exchange_n(&m, &expected, 11, 0, __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST);
	printf("flag %d calls %d was %u n %u before %lu m %lu swapped %d\n",
		__aarch64_have_lse_atomics, calls, was, n, before, m, swapped);
	return 0;
}
