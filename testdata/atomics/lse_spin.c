/* A test-and-set lock next to the counters its holder increments, all in
   one 16-byte object: the waiting threads store into the lock byte without
   pause. Exclusive sequences on the counters would fail each time such a
   store lands, and with sixteen threads the holder would not get through; the
   single instructions the helpers use on a processor that has them always
   complete. The counters are also incremented without the lock, so each
   total is exact only if every increment is atomic. */
#include <pthread.h>
#include <stdio.h>

#define THREADS 16
#define ROUNDS 20000

static struct {
	char lock;
	unsigned char c8;
	unsigned short c16;
	unsigned c32;
	unsigned long c64;
} s;
static long guarded;

static void *work(void *arg)
{
	int i;
	(void)arg;
	for (i = 0; i < ROUNDS; i++) {
		while (__atomic_test_and_set(&s.lock, __ATOMIC_SEQ_CST))
			;
		guarded++;
		__atomic_fetch_add(&s.c8, 1, __ATOMIC_SEQ_CST);
		__sync_fetch_and_add(&s.c16, 1);
		__atomic_add_fetch(&s.c32, 1, __ATOMIC_SEQ_CST);
		__sync_add_and_fetch(&s.c64, 1);
		__atomic_clear(&s.lock, __ATOMIC_SEQ_CST);
		__atomic_fetch_sub(&s.c8, 3, __ATOMIC_SEQ_CST);
		__atomic_fetch_sub(&s.c16, 2, __ATOMIC_SEQ_CST);
		__atomic_fetch_add(&s.c32, 2, __ATOMIC_SEQ_CST);
		__atomic_fetch_sub(&s.c64, 5, __ATOMIC_SEQ_CST);
	}
	return 0;
}

int main(void)
{
	pthread_t t[THREADS];
	long i;
	for (i = 0; i < THREADS; i++)
		if (pthread_create(&t[i], 0, work, 0))
			return 1;
	for (i = 0; i < THREADS; i++)
		pthread_join(t[i], 0);
	printf("guarded %ld c8 %d c16 %d c32 %u c64 %ld lock %d\n",
		guarded, s.c8, s.c16, s.c32, (long)s.c64, s.lock);
	return 0;
}
