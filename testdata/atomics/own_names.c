/* Functions of the program that have the names of builtins. A declaration
   with another type than gcc has for the builtin takes its place: calls reach
   the program's function. A declaration that is close to the builtin's type
   changes nothing; libatomic's prototypes of the generic functions are of
   that kind, and calls keep the builtin's arguments. Compared with gcc. */
#include <stdio.h>

typedef unsigned long size_t;

static int calls;

/* other types than the builtins': these are the functions that are called */
int __sync_fetch_and_add(int *p, int v)
{
	int old = *p;
	calls++;
	*p = old + v + 100;
	return old;
}

long __atomic_load_n(long *p, int a, int b)
{
	calls++;
	return *p + a + b;
}

static int __atomic_fetch_add_4(int *p, int v)
{
	calls++;
	return *p -= v;
}

void __atomic_thread_fence(long token)
{
	calls += (int)token;
}

int __sync_lock_test_and_set_8(long *p)
{
	calls++;
	return (int)*p + 7;
}

/* declared after its first use: only the later calls are the function's */
static int early(int *p) { return __sync_fetch_and_sub(p, 1); }
int __sync_fetch_and_sub(int *p, long by, long scale)
{
	calls++;
	return *p -= (int)(by * scale);
}

/* the builtins' own types: the builtins stay */
void __atomic_load(size_t, void *, void *, int);
void __atomic_store(size_t, void *, void *, int);
void __atomic_exchange(size_t, void *, void *, void *, int);
_Bool __atomic_compare_exchange(size_t, void *, void *, void *, int, int);
unsigned __atomic_fetch_or_4(volatile void *, unsigned, int);
int __atomic_fetch_and_4(void *, int, unsigned); /* close enough */
unsigned long __atomic_exchange_8();              /* no prototype */
void __sync_fetch_and_or();                       /* no prototype, type-generic */
void __atomic_signal_fence(unsigned);
_Bool __atomic_is_lock_free(size_t, const void *);

int main(void)
{
	int n = 5, m = 9;
	long l = 40, r = 0, v = 50, e = 50;
	unsigned u = 0xf0;

	printf("%d", __sync_fetch_and_add(&n, 1)); printf(" %d %d\n", n, calls);
	printf("%ld %d\n", __atomic_load_n(&l, 1, 2), calls);
	printf("%d", __atomic_fetch_add_4(&m, 4)); printf(" %d %d\n", m, calls);
	__atomic_thread_fence(10); printf("%d\n", calls);
	printf("%d %d\n", __sync_lock_test_and_set_8(&l), calls);
	n = 20;
	printf("%d", early(&n)); printf(" %d", n);
	printf(" %d", __sync_fetch_and_sub(&n, 3, 2)); printf(" %d %d\n", n, calls);

	__atomic_load(&l, &r, 5); printf("%ld", r);
	__atomic_store(&l, &v, 5); printf(" %ld", l);
	v = 60; __atomic_exchange(&l, &v, &r, 5); printf(" %ld %ld", l, r);
	printf(" %d", __atomic_compare_exchange(&l, &e, &v, 0, 5, 5)); printf(" %ld %ld", l, e);
	printf(" %u", __atomic_fetch_or_4(&u, 0x0f, 5)); printf(" %u", u);
	printf(" %d", __atomic_fetch_and_4(&u, 0x3c, 5)); printf(" %u", u);
	printf(" %lu", __atomic_exchange_8(&l, 77, 5)); printf(" %ld", l);
	__sync_fetch_and_or(&u, 0x100); printf(" %u", u);
	__atomic_signal_fence(5);
	printf(" %d %d\n", __atomic_is_lock_free(8, &l), calls);
	return 0;
}
