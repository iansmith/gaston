/* What a program has at run time without having written it (GAST-152): see
   runtime.h. With runtime_other.c it prints runtime.want. */
#include "runtime.h"

static void halves(const char *what, uwide v)
{
	printf("%s %016llx %016llx\n", what, (unsigned long long)(v >> 64), (unsigned long long)v);
}

static void wide_numbers(void)
{
	wide big = ((wide)0x0123456789abcdefLL << 64) | 0xfedcba9876543210ULL;
	uwide top = ~(uwide)0;

	halves("big / 1000003:", wide_div(big, 1000003));
	halves("big % 1000003:", wide_mod(big, 1000003));
	halves("-big / 77:", wide_div(-big, 77));
	halves("-big % 77:", wide_mod(-big, 77));
	halves("big / -big:", wide_div(big, -big));
	halves("top / 3:", uwide_div(top, 3));
	halves("top % 1000000007:", uwide_mod(top, 1000000007));
	halves("top / (top >> 1):", uwide_div(top, top >> 1));
	halves("big * 3:", wide_mul(big, 3));
	halves("-5 * big:", wide_mul(-5, big));
	halves("big >> 70:", wide_shift(big, -70));
	halves("-big >> 3:", wide_shift(-big, -3));
	halves("big << 9:", wide_shift(big, 9));
	printf("to double: %.1f %.1f\n", wide_to_double((wide)1 << 100), wide_to_double(-((wide)3 << 70)));
	printf("to float: %.1f\n", (double)uwide_to_float((uwide)1 << 127));
	printf("to long double: %.1Lf\n", wide_to_long_double(-((wide)1 << 90)));
	halves("from double:", double_to_wide(-0x1p100));
	halves("from float:", float_to_uwide(0x1p127f));
	halves("from long double:", long_double_to_wide(0x1.8p80L));
}

static void long_doubles(void)
{
	printf("long double: %.2Lf %.2Lf\n", ld_mix(7.5L, 2.5L), ld_mix(-1.25L, 0.5L));
	printf("order: %d %d %d %d\n", ld_order(1.0L, 2.0L), ld_order(2.0L, 2.0L), ld_order(3.0L, 2.0L),
		ld_order(__builtin_nanl(""), 2.0L));
	printf("from: %.3Lf\n", ld_from(-3, 1UL << 40, 0.125, 0.5f));
	printf("to: %ld %u %.3f\n", ld_to_long(-123456789.75L), ld_to_unsigned(4000000000.5L), ld_to_double(0.375L));
	printf("power: %.3f %.3f %.3Lf %.3f\n", __builtin_powi(1.5, 3), (double)__builtin_powif(2.0f, -2),
		__builtin_powil(-2.0L, 5), __builtin_powi(3.0, 0));
}

static void complexes(void)
{
	double _Complex p = c_mul(__builtin_complex(3.0, 4.0), __builtin_complex(1.0, -2.0));
	double _Complex q = c_div(p, __builtin_complex(1.0, -2.0));
	float _Complex pf = cf_mul(__builtin_complex(0.5f, 2.0f), __builtin_complex(4.0f, 8.0f));
	float _Complex qf = cf_div(pf, __builtin_complex(4.0f, 8.0f));
	long double _Complex pl = cl_mul(__builtin_complex(-1.5L, 2.0L), __builtin_complex(2.0L, 2.0L));
	long double _Complex ql = cl_div(pl, __builtin_complex(2.0L, 2.0L));
	/* An infinite factor gives an infinite product, whatever the other part
	   is (C11 G.5.1). */
	double _Complex inf = c_mul(__builtin_complex(__builtin_inf(), __builtin_nan("")), __builtin_complex(1.0, 1.0));
	double _Complex zero = c_div(__builtin_complex(1.0, 1.0), __builtin_complex(__builtin_inf(), __builtin_inf()));

	printf("complex: %.1f%+.1fi %.1f%+.1fi\n", __real__ p, __imag__ p, __real__ q, __imag__ q);
	printf("complex float: %.1f%+.1fi %.1f%+.1fi\n", (double)__real__ pf, (double)__imag__ pf,
		(double)__real__ qf, (double)__imag__ qf);
	printf("complex long double: %.1Lf%+.1Lfi %.1Lf%+.1Lfi\n", __real__ pl, __imag__ pl, __real__ ql, __imag__ ql);
	printf("infinite: %d %d, zero: %.1f %.1f\n", __builtin_isinf(__real__ inf) != 0, __builtin_isinf(__imag__ inf) != 0,
		__real__ zero + 0.0, __imag__ zero + 0.0);
}

/* ── a jump out of several calls ─────────────────────────────────────────── */

static jmp_buf out;

static void jumps(void)
{
	volatile int tries = 0;
	int got = setjmp(out);

	tries = tries + 1;
	if (got == 0)
		jump_back(out, 5, 7);
	else if (got == 7)
		jump_back(out, 0, 0); /* 0 arrives as 1 */
	printf("jumps: %d after %d tries\n", got, tries);

#ifndef __clang__
	/* The jump that a compiler makes itself, which clang has not for this
	   processor. */
	void *own[5];
	volatile int again = 0;
	if (__builtin_setjmp(own) == 0) {
		again = again + 1;
		__builtin_longjmp(own, 1);
	}
	printf("own jump: %d\n", again + 1);
#else
	printf("own jump: 2\n");
#endif
}

/* ── what another thread cannot come between ─────────────────────────────── */

/* One thread: what each form returns and leaves, in each size. */
static void alone(void)
{
	signed char c = 125;
	unsigned short s = 65534;
	int i = -7;
	unsigned long l = 0xf0f0f0f0f0f0f0f0UL;
	int expected;

	/* One printf for each: the order in which arguments are evaluated is
	   the compiler's. */
	printf("add: %d", __atomic_fetch_add(&c, 5, 5));
	printf(" %d", c);
	printf(" %d", __atomic_add_fetch(&c, -3, 5));
	printf(" %u", __atomic_fetch_add(&s, 3, 5));
	printf(" %u", s);
	printf(" %u\n", __atomic_sub_fetch(&s, 2, 5));
	printf("bits: %d", __atomic_fetch_or(&i, 6, 5));
	printf(" %d", i);
	printf(" %d", __atomic_and_fetch(&i, 0x7fff, 5));
	printf(" %lx", __atomic_fetch_xor(&l, 0xffUL << 56, 5));
	printf(" %lx", l);
	printf(" %lx", __atomic_fetch_and(&l, 0xffffUL << 48, 5));
	printf(" %lx", __atomic_nand_fetch(&l, 0xffUL << 48, 5));
	printf(" %lx", __atomic_fetch_nand(&l, 0xffffUL, 5));
	printf(" %lx\n", l);
	printf("exchange: %d", __atomic_exchange_n(&c, -128, 5));
	printf(" %d", c);
	printf(" %u", __atomic_exchange_n(&s, 40000, 5));
	printf(" %u\n", s);
	expected = 32761;
	printf("compare: %d", __atomic_compare_exchange_n(&i, &expected, 1, 0, 5, 5));
	printf(" %d %d", i, expected); /* not exchanged, and expected is what there is */
	printf(" %d", __atomic_compare_exchange_n(&i, &expected, 2, 0, 5, 5));
	printf(" %d %d", i, expected);
	printf(" %d", __sync_val_compare_and_swap(&c, -128, 9));
	printf(" %d", __sync_bool_compare_and_swap(&c, 8, 0));
	printf(" %d\n", c);
	__atomic_clear(&c, 5);
	printf("flag: %d", __atomic_test_and_set(&c, 5) != 0);
	printf(" %d", __atomic_test_and_set(&c, 5) != 0);
	__atomic_clear(&c, 5);
	printf(" %d\n", __atomic_test_and_set(&c, 5) != 0);
	__atomic_store_n(&l, 77, 5);
	printf("stored: %lu\n", __atomic_load_n(&l, 5));
}

/* main_round is this file's half of what the threads do. */
static void main_round(int round)
{
	unsigned short seen;
	uwide wide_seen;

	__atomic_fetch_add(&shared_sum, 3, 5);
	__atomic_fetch_xor(&shared_bits, (unsigned)round, 5);
	seen = __atomic_load_n(&shared_count, 5);
	while (!__atomic_compare_exchange_n(&shared_count, &seen, (unsigned short)(seen + 1), 1, 5, 5))
		;
	do
		wide_seen = shared_wide;
	while (!__sync_bool_compare_and_swap(&shared_wide, wide_seen, wide_seen + 1));
	while (__atomic_exchange_n(&shared_lock, 1, 5))
		sched_yield();
	guarded -= 1;
	__atomic_store_n(&shared_lock, 0, 5);
}

static void *work(void *arg)
{
	(void)arg;
	for (int round = 0; round < ROUNDS; round++) {
		main_round(round);
		other_round(round);
	}
	return 0;
}

static void together(void)
{
	void *threads[THREADS];

	for (int t = 0; t < THREADS; t++)
		if (pthread_create(&threads[t], 0, work, 0) != 0)
			printf("no thread %d\n", t);
	for (int t = 0; t < THREADS; t++)
		pthread_join(threads[t], 0);
	printf("threads: sum %ld, bits %x, count %u, guarded %ld\n", shared_sum, shared_bits, shared_count, guarded);
	halves("threads, 16 bytes:", shared_wide);
}

/* ── what a compiler asks the C library for ──────────────────────────────── */

struct record { long numbers[90]; char text[40]; };

__attribute__((noinline)) static char *anywhere(char *p) { return p; }

static void library(void)
{
	char text[40];
	char *unknown = anywhere(text); /* of a size that the compiler does not see */
	struct record first = { { 1, 2, 3 }, "record" }, second;
	int n = (int)__builtin_strlen("twelve chars");
	long numbers[n];
	char *room = __builtin_alloca(n);
	static char code[64];

	__builtin_memset(text, '.', sizeof text);
	__builtin_memcpy(text, "0123456789", 10);
	__builtin_memmove(text + 2, text, 8);
	text[12] = 0;
	printf("copies: %s %d %d\n", text, __builtin_memcmp(text, "0101", 4), __builtin_memcmp(text, "02", 2) < 0);

	/* The checked forms, which the headers of macOS make of the plain ones. */
	__builtin___memcpy_chk(text, "checked copy", 13, __builtin_object_size(text, 0));
	__builtin___strcat_chk(text, ", more", __builtin_object_size(text, 0));
	__builtin___memset_chk(unknown + 30, 0, 10, __builtin_object_size(unknown + 30, 0));
	__builtin___strcpy_chk(unknown + 20, "tail", __builtin_object_size(unknown + 20, 0));
	printf("checked: %s, %s, %d\n", text, text + 20, (int)__builtin_strlen(unknown));
	__builtin___snprintf_chk(text, sizeof text, 0, __builtin_object_size(text, 1), "%d-%s", 42, "printed");
	__builtin___memmove_chk(unknown + 1, unknown, 9, __builtin_object_size(unknown, 0));
	printf("checked: %s\n", text);

	second = first;
	second.numbers[89] = second.numbers[2] + n;
	for (int i = 0; i < n; i++)
		numbers[i] = room[i] = (char)i;
	printf("record: %s %ld %ld, %ld %d\n", second.text, second.numbers[89], second.numbers[50], numbers[n - 1], room[n - 2]);

	/* Memory that instructions were written into; here none were. */
	__builtin___clear_cache(code, code + sizeof code);
	printf("cache: cleared\n");
}

int main(void)
{
	wide_numbers();
	long_doubles();
	complexes();
	jumps();
	alone();
	together();
	library();
	return 0;
}
