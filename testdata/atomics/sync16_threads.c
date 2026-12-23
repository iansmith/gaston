/* The __sync_ builtins on __int128 under contention: eight threads work on
   shared 16-byte objects, and every total is exact only if each operation is
   atomic in both halves. The test runs it on musl and compares with gcc's
   program. */
#include <pthread.h>
#include <stdio.h>

#define THREADS 8
#define ROUNDS 20000

typedef unsigned __int128 u128;

static __int128 added;       /* carries from the low half into the high one */
static u128 subtracted;      /* borrows */
static u128 by_cas, by_bool_cas;
static u128 bits;
static u128 both;            /* the two halves always hold the same number */
static long torn;
static u128 lock;            /* a lock of 16 bytes */
static long locked;

static void *work(void *arg)
{
	long id = (long)arg, i;
	u128 mine = (u128)1 << (id * 16 + 3); /* a bit of this thread's own, in either half */
	for (i = 0; i < ROUNDS; i++) {
		u128 seen, now;

		__sync_fetch_and_add(&added, 0xffffffffffffff);
		__sync_sub_and_fetch(&subtracted, 0xffffffffffffff);

		for (seen = by_cas;;) {
			now = __sync_val_compare_and_swap(&by_cas, seen, seen + ((u128)1 << 60));
			if (now == seen)
				break;
			seen = now;
		}
		do seen = by_bool_cas; while (!__sync_bool_compare_and_swap(&by_bool_cas, seen, seen + ((u128)3 << 62)));

		/* each thread flips its bit an odd number of times in all */
		__sync_fetch_and_xor(&bits, mine);
		__sync_or_and_fetch(&bits, mine);
		__sync_and_and_fetch(&bits, ~mine);
		if (i % 2)
			__sync_xor_and_fetch(&bits, mine);

		/* a reader must never see halves of two different values */
		seen = __sync_fetch_and_add(&both, ((u128)1 << 64) + 1);
		if ((unsigned long)(seen >> 64) != (unsigned long)seen)
			__sync_fetch_and_add(&torn, 1);
		seen = __sync_lock_test_and_set(&both, ((u128)(id + 1) << 64) + id + 1);
		if ((unsigned long)(seen >> 64) != (unsigned long)seen)
			__sync_fetch_and_add(&torn, 1);

		while (__sync_lock_test_and_set(&lock, ((u128)1 << 100) + 1) != 0)
			;
		locked++;
		__sync_lock_release(&lock);
	}
	return 0;
}

static void show(const char *name, u128 v)
{
	printf("%s %016lx%016lx\n", name, (unsigned long)(v >> 64), (unsigned long)v);
}

int main(void)
{
	pthread_t t[THREADS];
	long i;
	for (i = 0; i < THREADS; i++)
		if (pthread_create(&t[i], 0, work, (void *)i))
			return 1;
	for (i = 0; i < THREADS; i++)
		pthread_join(t[i], 0);
	show("added", (u128)added);
	show("subtracted", subtracted);
	show("by_cas", by_cas);
	show("by_bool_cas", by_bool_cas);
	show("bits", bits);
	show("lock", lock);
	printf("locked %ld torn %ld\n", locked, torn);
	return 0;
}
