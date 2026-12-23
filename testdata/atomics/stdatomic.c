/* <stdatomic.h> with one thread, compared with gcc and its own header. */
#include <stdatomic.h>
#include <stdio.h>

struct pair { short a, b; };

static atomic_int counter = ATOMIC_VAR_INIT(5);
static atomic_flag flag = ATOMIC_FLAG_INIT;
static _Atomic double ratio;
static _Atomic struct pair both;
static const char text[] = "abcdefgh";
static const char *_Atomic cursor = text;

static int calls;
static atomic_int *where(void) { calls++; return &counter; }

int main(void)
{
	atomic_long big;
	atomic_uchar small;
	atomic_bool yes;
	atomic_ushort mid;
	atomic_ullong wide;
	atomic_size_t size;
	atomic_intptr_t ip;
	int e;
	long le;
	_Bool be;
	unsigned char ce;
	double de;
	struct pair p = {3, -4}, q = {0, 0};
	const char *s;
	memory_order mo = memory_order_seq_cst;

	atomic_init(&big, 1L << 40);
	atomic_init(&small, 250);
	atomic_init(&yes, 7);
	atomic_init(&mid, 65535);
	atomic_init(&wide, ~0ULL);
	atomic_init(&size, sizeof big);
	atomic_init(&ip, -1);
	printf("init %d %ld %d %d %d %llu %lu %ld\n", atomic_load(&counter), atomic_load(&big), atomic_load(&small),
		atomic_load(&yes), atomic_load(&mid), atomic_load(&wide), (unsigned long)atomic_load(&size), (long)atomic_load(&ip));

	atomic_store(&counter, 10);
	atomic_store_explicit(&big, -3, memory_order_release);
	printf("store %d %ld", atomic_load_explicit(&counter, memory_order_acquire), atomic_load_explicit(&big, mo));
	printf(" %d", atomic_exchange(&counter, 20)); printf(" %d", atomic_load(&counter));
	printf(" %ld", atomic_exchange_explicit(&big, 1L << 33, memory_order_acq_rel)); printf(" %ld\n", atomic_load(&big));

	printf("fetch %d", atomic_fetch_add(&counter, 5));
	printf(" %d", atomic_fetch_sub(&counter, 30));
	printf(" %d", atomic_fetch_or(&counter, 0x70));
	printf(" %d", atomic_fetch_and(&counter, 0x3c));
	printf(" %d", atomic_fetch_xor(&counter, -1));
	printf(" %d", atomic_load(&counter));
	printf(" %d", atomic_fetch_add_explicit(&small, 10, memory_order_relaxed)); printf(" %d", atomic_load(&small));
	printf(" %d", atomic_fetch_sub_explicit(&mid, 65536 + 1, mo)); printf(" %d", atomic_load(&mid));
	printf(" %llu", atomic_fetch_and_explicit(&wide, 0xff00ff00ff00ff00ULL, mo));
	printf(" %llx", atomic_fetch_or_explicit(&wide, 0x0f, mo));
	printf(" %llx", atomic_fetch_xor_explicit(&wide, 0xf0f, mo)); printf(" %llx\n", atomic_load(&wide));

	atomic_store(&counter, 100);
	e = 100; printf("cas %d", atomic_compare_exchange_strong(&counter, &e, 101)); printf(" %d %d", e, atomic_load(&counter));
	e = 100; printf(" %d", atomic_compare_exchange_strong(&counter, &e, 102)); printf(" %d %d", e, atomic_load(&counter));
	while (!atomic_compare_exchange_weak(&counter, &e, e * 2))
		;
	printf(" %d %d", e, atomic_load(&counter));
	le = 0; printf(" %d", atomic_compare_exchange_strong_explicit(&big, &le, 9, mo, memory_order_relaxed)); printf(" %ld %ld", le, atomic_load(&big));
	do ; while (!atomic_compare_exchange_weak_explicit(&big, &le, le + 1, mo, mo));
	printf(" %ld %ld", le, atomic_load(&big));
	ce = 4; printf(" %d", atomic_compare_exchange_strong(&small, &ce, 77)); printf(" %d %d", ce, atomic_load(&small));
	be = 1; printf(" %d", atomic_compare_exchange_strong(&yes, &be, 0)); printf(" %d %d\n", be, atomic_load(&yes));

	printf("flag %d", atomic_flag_test_and_set(&flag));
	printf(" %d", atomic_flag_test_and_set_explicit(&flag, memory_order_acquire));
	atomic_flag_clear(&flag); printf(" %d", atomic_flag_test_and_set(&flag));
	atomic_flag_clear_explicit(&flag, memory_order_release); printf(" %d\n", atomic_flag_test_and_set(&flag));

	atomic_store(&ratio, 2.5);
	printf("other %g", atomic_load(&ratio));
	printf(" %g", atomic_exchange(&ratio, -0.125)); printf(" %g", atomic_load(&ratio));
	de = -0.125; printf(" %d", atomic_compare_exchange_strong(&ratio, &de, 1e10)); printf(" %g", atomic_load(&ratio));
	de = 0; printf(" %d", atomic_compare_exchange_strong(&ratio, &de, 1)); printf(" %g", de);
	atomic_store(&both, p); q = atomic_load(&both); printf(" %d %d", q.a, q.b);
	p.a = 50; q = atomic_exchange(&both, p); printf(" %d %d", q.a, q.b);
	printf(" %d", atomic_compare_exchange_strong(&both, &p, q)); q = atomic_load(&both); printf(" %d %d", q.a, q.b);
	s = atomic_load(&cursor); printf(" %c", *s);
	s = atomic_exchange(&cursor, text + 3); printf(" %c%c", *s, *atomic_load(&cursor));
	s = text + 3; printf(" %d", atomic_compare_exchange_strong(&cursor, &s, text + 6)); printf(" %c\n", *atomic_load(&cursor));

	/* each argument is evaluated once */
	atomic_store(where(), 1);
	printf("once %d", atomic_fetch_add(where(), 2));
	printf(" %d", atomic_load(where()));
	e = 3; printf(" %d", atomic_compare_exchange_strong(where(), &e, 4));
	printf(" %d", atomic_exchange(where(), 0));
	printf(" %d\n", calls);

	atomic_thread_fence(memory_order_seq_cst);
	atomic_signal_fence(memory_order_seq_cst);
	printf("lockfree %d %d %d %d %d %d %d %d", atomic_is_lock_free(&counter), atomic_is_lock_free(&big),
		atomic_is_lock_free(&small), atomic_is_lock_free(&ratio), ATOMIC_INT_LOCK_FREE, ATOMIC_POINTER_LOCK_FREE,
		ATOMIC_BOOL_LOCK_FREE, ATOMIC_LLONG_LOCK_FREE);
	printf(" %d %d %d\n", (int)sizeof(atomic_flag), (int)sizeof(memory_order), kill_dependency(e) + 1);

	/* The six that are also functions: a name that is not followed by a
	   parenthesis is the function, here in operands that are not evaluated
	   (the definitions are libatomic's). */
	printf("functions %d %d %d %d %d %d\n",
		_Generic(&atomic_thread_fence, void (*)(memory_order): 1, default: 0),
		_Generic(atomic_signal_fence, void (*)(memory_order): 1, default: 0),
		_Generic(&atomic_flag_test_and_set, _Bool (*)(volatile atomic_flag *): 1, default: 0),
		_Generic(atomic_flag_test_and_set_explicit, _Bool (*)(volatile atomic_flag *, memory_order): 1, default: 0),
		_Generic(&atomic_flag_clear, void (*)(volatile atomic_flag *): 1, default: 0),
		(int)(sizeof(&atomic_flag_clear_explicit) == sizeof(void *)));
	return 0;
}
