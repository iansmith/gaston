/* The out-of-line atomic operations, called as libgcc declares them: every
   helper on tables of values, first as the entry point chose (with the
   processor's instructions if it has them), then with the flag cleared, which
   selects the exclusive sequences. Both give the same lines, and gcc's
   program, whose helpers are libgcc's, prints the same. */
#include <stdio.h>

extern _Bool __aarch64_have_lse_atomics;

typedef unsigned long u64;

/* Declared with 64-bit operands so that the caller passes and reads whole
   registers: a helper must ignore the bits above its size in an operand and
   return the previous value zero-extended. */
#define HELPERS(n, m) \
	u64 __aarch64_cas##n##m(u64 expected, u64 desired, void *p); \
	u64 __aarch64_swp##n##m(u64 v, void *p); \
	u64 __aarch64_ldadd##n##m(u64 v, void *p); \
	u64 __aarch64_ldclr##n##m(u64 v, void *p); \
	u64 __aarch64_ldeor##n##m(u64 v, void *p); \
	u64 __aarch64_ldset##n##m(u64 v, void *p);
/* libgcc's five memory orders */
#define ORDERS(n) HELPERS(n, _relax) HELPERS(n, _acq) HELPERS(n, _rel) HELPERS(n, _acq_rel) HELPERS(n, _sync)
ORDERS(1) ORDERS(2) ORDERS(4) ORDERS(8)

/* The 16-byte compare-and-swap: both values in two registers each. */
typedef unsigned __int128 u128;
#define CAS16(m) u128 __aarch64_cas16##m(u128 expected, u128 desired, u128 *p);
CAS16(_relax) CAS16(_acq) CAS16(_rel) CAS16(_acq_rel) CAS16(_sync)

static const u64 values[] = {
	0, 1, 2, 0x7f, 0x80, 0xff, 0x100, 0x7fff, 0x8000, 0xffff, 0x10000,
	0x7fffffff, 0x80000000, 0xffffffff, 0x100000000, 0x0123456789abcdef,
	0xfedcba9876543210, 0x7fffffffffffffff, 0x8000000000000000, 0xffffffffffffffff,
	0xa5a5a5a5a5a5a5a5, 0x5a5a5a5a5a5a5a5a,
};
#define N (sizeof values / sizeof values[0])

/* The object lies between two guards, which no operation may change. */
static struct { u64 before, object, after; } mem;

static u64 mask(int size) { return size == 8 ? ~0UL : (1UL << 8 * size) - 1; }

static void set(u64 v)
{
	mem.before = 0x1111111111111111;
	mem.object = v;
	mem.after = 0x2222222222222222;
}

/* a line of sums rather than a line per case: 22 * 22 cases per helper */
static u64 sum_old, sum_new, guards;

static void note(u64 old)
{
	sum_old = sum_old * 31 + old;
	sum_new = sum_new * 31 + mem.object;
	guards += mem.before != 0x1111111111111111 || mem.after != 0x2222222222222222;
}

static void report(const char *name)
{
	printf("%s old %016lx new %016lx guards %lu\n", name, sum_old, sum_new, guards);
	sum_old = sum_new = guards = 0;
}

#define RMW(name, n, m) \
	for (i = 0; i < N; i++) \
		for (j = 0; j < N; j++) { \
			set(values[i]); \
			note(__aarch64_##name##n##m(values[j], &mem.object)); \
		} \
	report(#name #n #m);

/* A compare-and-swap that must succeed (the object holds the expected value
   in its low bytes, whatever lies above them in the operand), and one that
   must fail unless the two values agree in those bytes. */
#define CAS(n, m) \
	for (i = 0; i < N; i++) \
		for (j = 0; j < N; j++) { \
			set(values[i]); \
			note(__aarch64_cas##n##m(values[i] ^ ~mask(n), values[j], &mem.object)); \
			set(values[i]); \
			note(__aarch64_cas##n##m(values[j], ~values[i], &mem.object)); \
		} \
	report("cas" #n #m);

static struct { u64 before; u128 object; u64 after; } wide;

static void wide_set(u64 hi, u64 lo)
{
	wide.before = 0x1111111111111111;
	wide.object = (u128)hi << 64 | lo;
	wide.after = 0x2222222222222222;
}

static void wide_note(u128 old)
{
	sum_old = (sum_old * 31 + (u64)(old >> 64)) * 31 + (u64)old;
	sum_new = (sum_new * 31 + (u64)(wide.object >> 64)) * 31 + (u64)wide.object;
	guards += wide.before != 0x1111111111111111 || wide.after != 0x2222222222222222;
}

/* It succeeds when both halves agree and fails when either differs. */
#define WIDE(m) \
	for (i = 0; i < N; i++) \
		for (j = 0; j < N; j++) { \
			u128 held = (u128)values[i] << 64 | values[j], other = (u128)values[j] << 64 | values[i]; \
			wide_set(values[i], values[j]); \
			wide_note(__aarch64_cas16##m(held, ~held, &wide.object)); \
			wide_set(values[i], values[j]); \
			wide_note(__aarch64_cas16##m(other, 5, &wide.object)); \
			wide_set(values[i], values[j]); \
			wide_note(__aarch64_cas16##m(held ^ 1, 6, &wide.object)); \
			wide_set(values[i], values[j]); \
			wide_note(__aarch64_cas16##m(held ^ (u128)1 << 127, 7, &wide.object)); \
		} \
	report("cas16" #m);

#define ALL(n, m) CAS(n, m) RMW(swp, n, m) RMW(ldadd, n, m) RMW(ldclr, n, m) RMW(ldeor, n, m) RMW(ldset, n, m)
#define SIZES(m) ALL(1, m) ALL(2, m) ALL(4, m) ALL(8, m)

static void all(void)
{
	unsigned long i, j;
	SIZES(_relax) SIZES(_acq) SIZES(_rel) SIZES(_acq_rel) SIZES(_sync)
	WIDE(_relax) WIDE(_acq) WIDE(_rel) WIDE(_acq_rel) WIDE(_sync)
}

int main(void)
{
	/* 1 on a processor with the instructions; gcc's program has it from a
	   constructor of libgcc, gaston's from the entry point. */
	printf("flag %d\n", __aarch64_have_lse_atomics);
	all();
	__aarch64_have_lse_atomics = 0;
	puts("exclusive sequences");
	all();
	return 0;
}
