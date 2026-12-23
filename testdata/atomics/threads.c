/* The atomic builtins and <stdatomic.h> under contention: several threads
   work on shared objects, and every total is exact only if each operation is
   atomic. The test runs it on musl and compares with gcc's program. */
#include <pthread.h>
#include <stdatomic.h>
#include <stdio.h>

#define THREADS 8
#define ROUNDS 20000

struct pair { int up, down; };

static int by_sync;
static long by_atomic;
static unsigned char narrow;
static unsigned short narrow16;
static int by_bool_cas, by_val_cas;
static long by_weak_cas;
static unsigned long bits;
static long token, taken[THREADS];
static long highest;
static struct pair both;
static long torn;
static atomic_long by_header;
static atomic_uint by_header_cas;

/* objects that only a lock makes safe */
static int lock;
static long locked;
static char flag;
static long flagged;
static atomic_flag header_flag = ATOMIC_FLAG_INIT;
static long header_flagged;

static void *work(void *arg)
{
	long id = (long)arg, i;
	for (i = 0; i < ROUNDS; i++) {
		int seen;
		long lseen, mine = id * ROUNDS + i;
		unsigned useen;
		struct pair was, next;

		__sync_fetch_and_add(&by_sync, 1);
		__atomic_add_fetch(&by_atomic, 3, __ATOMIC_SEQ_CST);
		__atomic_fetch_add(&narrow, 1, __ATOMIC_RELAXED);
		__sync_sub_and_fetch(&narrow16, 3);

		do seen = by_bool_cas; while (!__sync_bool_compare_and_swap(&by_bool_cas, seen, seen + 1));
		for (seen = by_val_cas;;) {
			int now = __sync_val_compare_and_swap(&by_val_cas, seen, seen + 2);
			if (now == seen)
				break;
			seen = now;
		}
		lseen = __atomic_load_n(&by_weak_cas, __ATOMIC_RELAXED);
		while (!__atomic_compare_exchange_n(&by_weak_cas, &lseen, lseen + 5, 1, __ATOMIC_SEQ_CST, __ATOMIC_RELAXED))
			;

		/* each thread flips one bit of its own an odd number of times in
		   all, one an even number of times, and sets one */
		if (i % 3 == 0)
			__atomic_fetch_xor(&bits, 1UL << id, __ATOMIC_SEQ_CST);
		if (i & 1)
			__atomic_xor_fetch(&bits, 1UL << (id + 32), __ATOMIC_SEQ_CST);
		else
			__atomic_or_fetch(&bits, 1UL << (id + 16), __ATOMIC_SEQ_CST);

		/* what is put in is taken out exactly once */
		taken[id] += __atomic_exchange_n(&token, mine, __ATOMIC_SEQ_CST);

		lseen = __atomic_load_n(&highest, __ATOMIC_SEQ_CST);
		while (lseen < mine && !__atomic_compare_exchange_n(&highest, &lseen, mine, 0, __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST))
			;

		/* two members that change together */
		__atomic_load(&both, &was, __ATOMIC_SEQ_CST);
		do {
			if (was.up + was.down != 0)
				__sync_fetch_and_add(&torn, 1);
			next.up = was.up + 1;
			next.down = was.down - 1;
		} while (!__atomic_compare_exchange(&both, &was, &next, 0, __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST));

		atomic_fetch_add(&by_header, 7);
		useen = atomic_load(&by_header_cas);
		while (!atomic_compare_exchange_weak(&by_header_cas, &useen, useen + 1))
			;

		while (__sync_lock_test_and_set(&lock, 1))
			;
		locked++;
		__sync_lock_release(&lock);

		while (__atomic_test_and_set(&flag, __ATOMIC_ACQUIRE))
			;
		flagged += 2;
		__atomic_clear(&flag, __ATOMIC_RELEASE);

		while (atomic_flag_test_and_set(&header_flag))
			;
		header_flagged += 3;
		atomic_flag_clear(&header_flag);
	}
	return 0;
}

int main(void)
{
	pthread_t t[THREADS];
	long i, sum = 0;
	for (i = 0; i < THREADS; i++)
		if (pthread_create(&t[i], 0, work, (void *)i)) {
			puts("pthread_create failed");
			return 1;
		}
	for (i = 0; i < THREADS; i++)
		pthread_join(t[i], 0);
	for (i = 0; i < THREADS; i++)
		sum += taken[i];
	__sync_synchronize();
	printf("sync %d atomic %ld narrow %d %d\n", by_sync, by_atomic, narrow, narrow16);
	printf("cas %d %d %ld\n", by_bool_cas, by_val_cas, by_weak_cas);
	printf("bits %lx\n", bits);
	/* every value put in, less the one still there */
	printf("token %d\n", sum + token == (long)THREADS * ROUNDS * ((long)THREADS * ROUNDS - 1) / 2);
	printf("highest %ld\n", highest);
	printf("pair %d %d torn %ld\n", both.up, both.down, torn);
	printf("header %ld %u\n", atomic_load(&by_header), atomic_load(&by_header_cas));
	printf("locks %ld %ld %ld\n", locked, flagged, header_flagged);
	return 0;
}
