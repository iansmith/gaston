/* Objects of _Atomic type updated by the operators of the language from
   several threads: ++, --, the compound assignments and plain assignment.
   Every total is exact only if each of them is one atomic step. The test runs
   it on musl and compares with gcc's program. */
#include <pthread.h>
#include <stdatomic.h>
#include <stdio.h>

#define THREADS 8
#define ROUNDS 20000

struct pair { int up, down; };
struct holder { char tag; _Atomic int count; _Atomic long sum; };

static _Atomic unsigned char c8;
static _Atomic short s16;
static _Atomic int i32;
static _Atomic long l64;
static _Atomic unsigned long long u64;
static _Atomic unsigned long product = 1;
static _Atomic unsigned shifted = 1;
static _Atomic unsigned long bits;
static _Atomic _Bool toggled;
static _Atomic float f32;
static _Atomic double f64;
static _Atomic float _Complex z32;
static long table[4];
static _Atomic(long *) cursor = table;
static _Atomic int counters[3];
static struct holder held = {'h', 0, 0};
static atomic_int by_typedef;
static atomic_ullong by_both;
static _Atomic struct pair both;
static _Atomic long torn;

static void *work(void *arg)
{
	long id = (long)arg, i;
	_Atomic int *slot = &counters[id % 3];
	for (i = 0; i < ROUNDS; i++) {
		struct pair seen, next;

		c8++;
		++s16;
		s16 += 2;
		i32 += 3;
		i32--;
		l64 -= 2;
		u64 += id;
		product *= 3;               /* no single instruction: compare and swap */
		shifted <<= 1; shifted >>= 1; shifted %= 1000003;
		if (i % 3 == 0)
			bits ^= 1UL << id;
		bits |= 1UL << (id + 16);
		bits &= ~(1UL << (id + 32));
		toggled ^= 1;
		f32 += 1;
		f64 += 0.5;
		f64++;
		z32 += 1.0f + 2.0fi;       /* 8 bytes: both parts in one step */
		z32 -= 1.0fi;
		cursor++;
		(*slot)++;
		held.count += 2;
		held.sum -= id;
		by_typedef++;
		atomic_fetch_add(&by_typedef, 1);
		by_both += 5;

		/* a whole structure is stored and read in one piece */
		next.up = (int)(id * ROUNDS + i);
		next.down = -next.up;
		both = next;
		seen = both;
		if (seen.up + seen.down != 0)
			torn++;
	}
	return 0;
}

int main(void)
{
	pthread_t t[THREADS];
	long i;
	for (i = 0; i < THREADS; i++)
		if (pthread_create(&t[i], 0, work, (void *)i)) {
			puts("pthread_create failed");
			return 1;
		}
	for (i = 0; i < THREADS; i++)
		pthread_join(t[i], 0);
	printf("widths %d %d %d %ld %llu\n", c8, s16, i32, l64, u64);
	printf("loops %lu %u %lx %d\n", product, shifted, bits, toggled);
	printf("fp %g %g\n", f32, f64);
	{
		float _Complex z = z32;
		printf("complex %g %g\n", __real__ z, __imag__ z);
	}
	printf("cursor %ld\n", (long)(cursor - table));
	printf("members %d %d %d %d %ld\n", counters[0], counters[1], counters[2], held.count, held.sum);
	printf("header %d %llu\n", by_typedef, by_both);
	printf("torn %ld\n", torn);
	return 0;
}
