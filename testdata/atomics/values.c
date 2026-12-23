/* The __sync_ and __atomic_ builtins with one thread: every family on every
   integer type, the results and what is left in the object. The test compares
   the output with that of gcc. */
#include <stdio.h>

#define SHOW(v) printf(" %lld", (long long)(v))
#define SEQ 5

/* x starts as a for every operation; b arrives as a long long and is
   converted by the builtin. */
#define OPS(T, tag) \
static void sync_##tag(long long a, long long b) { \
	T x, r; \
	printf("sync " #tag " %lld %lld:", a, b); \
	x = (T)a; r = __sync_fetch_and_add(&x, b); SHOW(r); SHOW(x); \
	x = (T)a; r = __sync_fetch_and_sub(&x, b); SHOW(r); SHOW(x); \
	x = (T)a; r = __sync_fetch_and_or(&x, b); SHOW(r); SHOW(x); \
	x = (T)a; r = __sync_fetch_and_and(&x, b); SHOW(r); SHOW(x); \
	x = (T)a; r = __sync_fetch_and_xor(&x, b); SHOW(r); SHOW(x); \
	x = (T)a; r = __sync_fetch_and_nand(&x, b); SHOW(r); SHOW(x); \
	x = (T)a; r = __sync_add_and_fetch(&x, b); SHOW(r); SHOW(x); \
	x = (T)a; r = __sync_sub_and_fetch(&x, b); SHOW(r); SHOW(x); \
	x = (T)a; r = __sync_or_and_fetch(&x, b); SHOW(r); SHOW(x); \
	x = (T)a; r = __sync_and_and_fetch(&x, b); SHOW(r); SHOW(x); \
	x = (T)a; r = __sync_xor_and_fetch(&x, b); SHOW(r); SHOW(x); \
	x = (T)a; r = __sync_nand_and_fetch(&x, b); SHOW(r); SHOW(x); \
	x = (T)a; r = __sync_lock_test_and_set(&x, b); SHOW(r); SHOW(x); \
	x = (T)a; SHOW(__sync_bool_compare_and_swap(&x, a, b)); SHOW(x); \
	x = (T)a; SHOW(__sync_bool_compare_and_swap(&x, a + 1, b)); SHOW(x); \
	x = (T)a; r = __sync_val_compare_and_swap(&x, a, b); SHOW(r); SHOW(x); \
	x = (T)a; r = __sync_val_compare_and_swap(&x, b + 1, b); SHOW(r); SHOW(x); \
	x = (T)a; __sync_lock_release(&x); SHOW(x); \
	/* the operands name the object itself */ \
	x = (T)a; SHOW(__sync_bool_compare_and_swap(&x, x, x + 1)); SHOW(x); \
	x = (T)a; r = __sync_add_and_fetch(&x, x); SHOW(r); SHOW(x); \
	printf("\n"); \
} \
static void atomic_##tag(long long a, long long b) { \
	T x, r, e, v; \
	_Bool ok; \
	printf("atomic " #tag " %lld %lld:", a, b); \
	x = (T)a; r = __atomic_load_n(&x, SEQ); SHOW(r); \
	x = (T)a; __atomic_store_n(&x, b, SEQ); SHOW(x); \
	x = (T)a; r = __atomic_exchange_n(&x, b, SEQ); SHOW(r); SHOW(x); \
	x = (T)a; e = (T)a; ok = __atomic_compare_exchange_n(&x, &e, b, 0, SEQ, SEQ); SHOW(ok); SHOW(e); SHOW(x); \
	x = (T)a; e = (T)(a + 1); ok = __atomic_compare_exchange_n(&x, &e, b, 0, SEQ, SEQ); SHOW(ok); SHOW(e); SHOW(x); \
	x = (T)a; e = (T)a; do ok = __atomic_compare_exchange_n(&x, &e, b, 1, 4, 0); while (!ok); SHOW(e); SHOW(x); \
	x = (T)a; r = __atomic_fetch_add(&x, b, SEQ); SHOW(r); SHOW(x); \
	x = (T)a; r = __atomic_fetch_sub(&x, b, SEQ); SHOW(r); SHOW(x); \
	x = (T)a; r = __atomic_fetch_or(&x, b, SEQ); SHOW(r); SHOW(x); \
	x = (T)a; r = __atomic_fetch_and(&x, b, SEQ); SHOW(r); SHOW(x); \
	x = (T)a; r = __atomic_fetch_xor(&x, b, SEQ); SHOW(r); SHOW(x); \
	x = (T)a; r = __atomic_fetch_nand(&x, b, SEQ); SHOW(r); SHOW(x); \
	x = (T)a; r = __atomic_add_fetch(&x, b, 0); SHOW(r); SHOW(x); \
	x = (T)a; r = __atomic_sub_fetch(&x, b, 1); SHOW(r); SHOW(x); \
	x = (T)a; r = __atomic_or_fetch(&x, b, 2); SHOW(r); SHOW(x); \
	x = (T)a; r = __atomic_and_fetch(&x, b, 3); SHOW(r); SHOW(x); \
	x = (T)a; r = __atomic_xor_fetch(&x, b, 4); SHOW(r); SHOW(x); \
	x = (T)a; r = __atomic_nand_fetch(&x, b, 5); SHOW(r); SHOW(x); \
	/* the generic forms: values by pointer */ \
	x = (T)a; r = 0; __atomic_load(&x, &r, SEQ); SHOW(r); \
	x = (T)a; v = (T)b; __atomic_store(&x, &v, SEQ); SHOW(x); \
	x = (T)a; v = (T)b; r = 0; __atomic_exchange(&x, &v, &r, SEQ); SHOW(r); SHOW(x); \
	x = (T)a; e = (T)a; v = (T)b; ok = __atomic_compare_exchange(&x, &e, &v, 0, SEQ, SEQ); SHOW(ok); SHOW(e); SHOW(x); \
	x = (T)a; e = (T)b; v = (T)(b + 1); ok = __atomic_compare_exchange(&x, &e, &v, 0, SEQ, SEQ); SHOW(ok); SHOW(e); SHOW(x); \
	printf("\n"); \
}

OPS(char, c)
OPS(signed char, sc)
OPS(unsigned char, uc)
OPS(short, s)
OPS(unsigned short, us)
OPS(int, i)
OPS(unsigned, u)
OPS(long, l)
OPS(unsigned long, ul)
OPS(long long, ll)
OPS(unsigned long long, ull)

static const long long vals[][2] = {
	{0, 1}, {1, -1}, {-1, 1}, {0x7f, 1}, {0x80, 0x80}, {0xff, 0x101}, {0x55, 0x0f},
	{0x7fff, 1}, {0x8000, -0x8000}, {0xffff, 0x10001}, {0x1234, 0x00ff},
	{0x7fffffff, 1}, {0x80000000LL, 0x80000000LL}, {0xffffffffLL, 0x100000001LL},
	{0x12345678, 0x0f0f0f0f}, {0x7fffffffffffffffLL, 1}, {-0x7fffffffffffffffLL - 1, -1},
	{0x0123456789abcdefLL, 0x00ff00ff00ff00ffLL}, {-2, -3},
};

/* The names with the operand size: unsigned integers of that size. */
#define SIZED(n, T) \
static void sized_##n(long long a, long long b) { \
	T x, e; \
	printf("sized " #n " %lld %lld:", a, b); \
	x = (T)a; SHOW(__sync_fetch_and_add_##n(&x, b)); SHOW(x); \
	x = (T)a; SHOW(__sync_fetch_and_nand_##n(&x, b)); SHOW(x); \
	x = (T)a; SHOW(__sync_sub_and_fetch_##n(&x, b)); SHOW(x); \
	x = (T)a; SHOW(__sync_nand_and_fetch_##n(&x, b)); SHOW(x); \
	x = (T)a; SHOW(__sync_bool_compare_and_swap_##n(&x, a, b)); SHOW(x); \
	x = (T)a; SHOW(__sync_val_compare_and_swap_##n(&x, a, b)); SHOW(x); \
	x = (T)a; SHOW(__sync_lock_test_and_set_##n(&x, b)); SHOW(x); \
	x = (T)a; __sync_lock_release_##n(&x); SHOW(x); \
	x = (T)a; SHOW(__atomic_load_##n(&x, SEQ)); \
	x = (T)a; __atomic_store_##n(&x, b, SEQ); SHOW(x); \
	x = (T)a; SHOW(__atomic_exchange_##n(&x, b, SEQ)); SHOW(x); \
	x = (T)a; e = (T)a; SHOW(__atomic_compare_exchange_##n(&x, &e, b, 0, SEQ, SEQ)); SHOW(e); SHOW(x); \
	x = (T)a; e = (T)b; SHOW(__atomic_compare_exchange_##n(&x, &e, b, 0, SEQ, SEQ)); SHOW(e); SHOW(x); \
	x = (T)a; SHOW(__atomic_fetch_add_##n(&x, b, SEQ)); SHOW(x); \
	x = (T)a; SHOW(__atomic_fetch_xor_##n(&x, b, SEQ)); SHOW(x); \
	x = (T)a; SHOW(__atomic_add_fetch_##n(&x, b, SEQ)); SHOW(x); \
	x = (T)a; SHOW(__atomic_and_fetch_##n(&x, b, SEQ)); SHOW(x); \
	x = (T)a; SHOW(__atomic_nand_fetch_##n(&x, b, SEQ)); SHOW(x); \
	printf("\n"); \
}

SIZED(1, signed char)
SIZED(2, short)
SIZED(4, int)
SIZED(8, long)

struct pair { short a, b; };
struct mixed { int n; float f; };

static volatile int shared = 40;
static int table[3] = {7, 8, 9};
static const char text[] = "0123456789";

static int calls;
static int order(void) { calls++; return SEQ; }

int main(void)
{
	unsigned i;
	for (i = 0; i < sizeof vals / sizeof vals[0]; i++) {
		long long a = vals[i][0], b = vals[i][1];
		sync_c(a, b); sync_sc(a, b); sync_uc(a, b); sync_s(a, b); sync_us(a, b);
		sync_i(a, b); sync_u(a, b); sync_l(a, b); sync_ul(a, b); sync_ll(a, b); sync_ull(a, b);
		atomic_c(a, b); atomic_sc(a, b); atomic_uc(a, b); atomic_s(a, b); atomic_us(a, b);
		atomic_i(a, b); atomic_u(a, b); atomic_l(a, b); atomic_ul(a, b); atomic_ll(a, b); atomic_ull(a, b);
		sized_1(a, b); sized_2(a, b); sized_4(a, b); sized_8(a, b);
	}

	/* pointers: the value is added as it is, not scaled */
	{
		const char *p = text, *q, *e;
		int *ip = table;
		q = __sync_fetch_and_add(&p, 4); printf("ptr %c %c", *q, *p);
		q = __sync_sub_and_fetch(&p, 1); printf(" %c %c", *q, *p);
		q = __atomic_exchange_n(&p, text + 7, SEQ); printf(" %c %c", *q, *p);
		e = text + 7; printf(" %d", __atomic_compare_exchange_n(&p, &e, text + 1, 0, SEQ, SEQ)); printf(" %c %c", *e, *p);
		e = text + 9; printf(" %d", __atomic_compare_exchange_n(&p, &e, text + 2, 0, SEQ, SEQ)); printf(" %c %c", *e, *p);
		printf(" %d", __sync_bool_compare_and_swap(&p, text + 1, text + 5)); printf(" %c", *p);
		q = __sync_val_compare_and_swap(&p, text, text + 6); printf(" %c %c", *q, *p);
		q = __atomic_load_n(&p, SEQ); printf(" %c", *q);
		__atomic_store_n(&p, text + 8, SEQ); printf(" %c", *p);
		ip = __atomic_add_fetch(&ip, sizeof(int), SEQ); printf(" %d", *ip);
		ip = __atomic_fetch_add(&ip, sizeof(int), SEQ); printf(" %d", *ip);
		__sync_lock_release(&ip); printf(" %d\n", ip == 0);
	}

	/* _Bool and the flag */
	{
		_Bool b = 0, r, e;
		unsigned char flag = 0;
		char wide[4] = {0, 9, 9, 9};
		r = __atomic_exchange_n(&b, 2, SEQ); printf("bool %d %d", r, b);
		__atomic_store_n(&b, 0, SEQ); printf(" %d", b);
		__atomic_store_n(&b, 256, SEQ); printf(" %d", b);
		printf(" %d", __atomic_load_n(&b, SEQ));
		e = 1; printf(" %d", __atomic_compare_exchange_n(&b, &e, 0, 0, SEQ, SEQ)); printf(" %d %d", e, b);
		e = 1; printf(" %d", __atomic_compare_exchange_n(&b, &e, 1, 0, SEQ, SEQ)); printf(" %d %d", e, b);
		printf(" %d", __sync_bool_compare_and_swap(&b, 0, 1)); printf(" %d", b);
		printf(" %d", __sync_lock_test_and_set(&b, 0)); printf(" %d", b);
		printf(" | %d", __atomic_test_and_set(&flag, SEQ)); printf(" %d", flag);
		printf(" %d", __atomic_test_and_set(&flag, SEQ)); printf(" %d", flag);
		__atomic_clear(&flag, SEQ); printf(" %d", flag);
		printf(" %d", __atomic_test_and_set(wide, SEQ)); printf(" %d%d%d%d", wide[0], wide[1], wide[2], wide[3]);
		__atomic_clear((_Bool *)(wide + 1), SEQ); printf(" %d%d%d%d\n", wide[0], wide[1], wide[2], wide[3]);
	}

	/* objects that are not integers, by the generic forms */
	{
		struct pair p = {1, -2}, p2 = {30, 40}, pr = {0, 0}, pe;
		struct mixed m = {5, 1.5f}, m2 = {6, 2.5f}, mr = {0, 0}, me;
		float f = 1.25f, f2 = -3.5f, fr = 0;
		double d = 2.5, d2 = 1e100, dr = 0, de;
		void *vp = &p, *vr = 0, *vn = &m;
		__atomic_load(&p, &pr, SEQ); printf("generic %d %d", pr.a, pr.b);
		__atomic_exchange(&p, &p2, &pr, SEQ); printf(" %d %d %d %d", pr.a, pr.b, p.a, p.b);
		pe = p2; printf(" %d", __atomic_compare_exchange(&p, &pe, &pr, 0, SEQ, SEQ)); printf(" %d %d %d %d", pe.a, pe.b, p.a, p.b);
		pe = p2; printf(" %d", __atomic_compare_exchange(&p, &pe, &p2, 1, SEQ, SEQ)); printf(" %d %d %d %d", pe.a, pe.b, p.a, p.b);
		__atomic_store(&m, &m2, SEQ); printf(" | %d %g", m.n, m.f);
		__atomic_exchange(&m, &mr, &me, SEQ); printf(" %d %g %d %g", me.n, me.f, m.n, m.f);
		me = mr; printf(" %d", __atomic_compare_exchange(&m, &me, &m2, 0, SEQ, SEQ)); printf(" %d %g", m.n, m.f);
		__atomic_load(&f, &fr, SEQ); printf(" | %g", fr);
		__atomic_exchange(&f, &f2, &fr, SEQ); printf(" %g %g", fr, f);
		__atomic_store(&d, &d2, SEQ); printf(" %g", d);
		__atomic_exchange(&d, &dr, &de, SEQ); printf(" %g %g", de, d);
		de = 0; printf(" %d", __atomic_compare_exchange(&d, &de, &d2, 0, SEQ, SEQ)); printf(" %g", d);
		de = 1; printf(" %d", __atomic_compare_exchange(&d, &de, &d2, 0, SEQ, SEQ)); printf(" %g %g", de, d);
		__atomic_load(&vp, &vr, SEQ); printf(" %d", vr == (void *)&p);
		__atomic_exchange(&vp, &vn, &vr, SEQ); printf(" %d %d\n", vr == (void *)&p, vp == (void *)&m);
	}

	/* a volatile global, an array as the pointer, arguments with side effects */
	{
		int n = 0;
		long big[2] = {1, 2};
		printf("misc %d", __sync_fetch_and_add(&shared, 2)); printf(" %d", shared);
		printf(" %d", __atomic_add_fetch(&shared, -50, order())); printf(" %d", shared);
		printf(" %d", __sync_add_and_fetch(table, 100)); printf(" %d %d", table[0], table[1]);
		printf(" %d", __atomic_fetch_sub(&table[2], 9, SEQ)); printf(" %d", table[2]);
		printf(" %ld", __atomic_exchange_n(big + 1, 77, order())); printf(" %ld %ld", big[0], big[1]);
		printf(" %d", __atomic_load_n(&table[n++], order())); printf(" %d", n);
		__atomic_store_n(&table[n++], n + 10, order()); printf(" %d %d", table[1], n);
		printf(" %d", __atomic_compare_exchange_n(&shared, &n, 1, calls++, order(), order())); printf(" %d %d", n, calls);
		__sync_synchronize(); __atomic_thread_fence(order()); __atomic_signal_fence(order());
		printf(" %d\n", calls);
	}

	printf("lockfree %d %d %d %d %d %d %d %d %d %d\n",
		__atomic_always_lock_free(1, 0), __atomic_always_lock_free(2, 0),
		__atomic_always_lock_free(4, 0), __atomic_always_lock_free(8, 0),
		__atomic_always_lock_free(sizeof(long), &shared), __atomic_always_lock_free(3, 0),
		__atomic_is_lock_free(1, 0), __atomic_is_lock_free(4, &shared),
		__atomic_is_lock_free(sizeof(void *), 0), __atomic_always_lock_free(0, 0));
	/* the type an address points to gives the alignment */
	printf("aligned %d %d %d %d %d %d %d\n",
		__atomic_always_lock_free(4, &shared), __atomic_always_lock_free(8, table),
		__atomic_always_lock_free(2, text), __atomic_always_lock_free(1, text),
		__atomic_always_lock_free(8, (void *)0), __atomic_always_lock_free(8, (long *)table),
		__atomic_always_lock_free(2, (void *)table));
	return 0;
}
