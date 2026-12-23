/* The __sync_ builtins on __int128 and their names ending in _16: gcc has
   them on a 16-byte compare-and-swap (and so predefines
   __GCC_HAVE_SYNC_COMPARE_AND_SWAP_16), each a loop around libgcc's helper.
   Tables of values, compared with gcc's program. */
#include <stdio.h>

#ifndef __GCC_HAVE_SYNC_COMPARE_AND_SWAP_16
#error the 16-byte compare-and-swap is not announced
#endif

typedef __int128 i128;
typedef unsigned __int128 u128;

#define W(hi, lo) (((u128)(hi) << 64) | (lo))

/* as halves: gaston does not fold a 128-bit shift in a static initializer */
static const unsigned long halves[][2] = {
	{0, 0}, {0, 1}, {0, 2}, {0, 0x7fffffffffffffff}, {0, 0x8000000000000000}, {0, 0xffffffffffffffff},
	{1, 0}, {1, 1}, {0x7fffffffffffffff, 0xffffffffffffffff}, {0x8000000000000000, 0},
	{0xffffffffffffffff, 0xffffffffffffffff}, {0xffffffffffffffff, 0},
	{0x0123456789abcdef, 0xfedcba9876543210}, {0xa5a5a5a5a5a5a5a5, 0x5a5a5a5a5a5a5a5a},
};
#define N (sizeof halves / sizeof halves[0])
static u128 values[N];

static void show(u128 v) { printf(" %016lx%016lx", (unsigned long)(v >> 64), (unsigned long)v); }

/* The object lies between two guards, which no operation may change. */
static struct { u128 before; i128 s; u128 u; u128 after; } mem;

static int signed_calls;
static i128 *signed_object(void) { signed_calls++; return &mem.s; }

int main(void)
{
	unsigned long i, j;
	for (i = 0; i < N; i++)
		values[i] = W(halves[i][0], halves[i][1]);
	mem.before = W(1, 2);
	mem.after = W(3, 4);
	for (i = 0; i < N; i++)
		for (j = 0; j < N; j++) {
			u128 a = values[i], b = values[j];
			printf("%lu %lu:", i, j);
#define BOTH(name) \
			mem.s = (i128)a; show((u128)name(&mem.s, (i128)b)); show((u128)mem.s); \
			mem.u = a; show(name(&mem.u, b)); show(mem.u);
			BOTH(__sync_fetch_and_add) BOTH(__sync_fetch_and_sub)
			printf("\n ");
			BOTH(__sync_fetch_and_or) BOTH(__sync_fetch_and_and)
			printf("\n ");
			BOTH(__sync_fetch_and_xor) BOTH(__sync_fetch_and_nand)
			printf("\n ");
			BOTH(__sync_add_and_fetch) BOTH(__sync_sub_and_fetch)
			printf("\n ");
			BOTH(__sync_or_and_fetch) BOTH(__sync_and_and_fetch)
			printf("\n ");
			BOTH(__sync_xor_and_fetch) BOTH(__sync_nand_and_fetch)
			printf("\n ");
			BOTH(__sync_lock_test_and_set)
			mem.u = a; __sync_lock_release(&mem.u); show(mem.u);
			mem.u = a; show(__sync_val_compare_and_swap(&mem.u, a, b)); show(mem.u);
			mem.u = a; show(__sync_val_compare_and_swap(&mem.u, b, ~a)); show(mem.u);
			mem.u = a; printf(" %d", __sync_bool_compare_and_swap(&mem.u, a, b)); show(mem.u);
			mem.u = a; printf(" %d", __sync_bool_compare_and_swap(&mem.u, b, ~a)); show(mem.u);
			printf("\n");
		}

	/* operands of other types convert to the object's */
	mem.s = 5;
	show((u128)__sync_fetch_and_add(&mem.s, -7)); show((u128)mem.s);
	show((u128)__sync_sub_and_fetch(&mem.s, 1u)); show((u128)mem.s);
	show((u128)__sync_val_compare_and_swap(&mem.s, -3, 'x')); show((u128)mem.s);
	printf(" %d", __sync_bool_compare_and_swap(&mem.s, 120L, -1LL)); show((u128)mem.s);
	printf("\n");

	/* the names with a size take any pointer */
	{
		long pair[2] __attribute__((aligned(16))) = {3, 4};
		show(__sync_fetch_and_add_16(pair, W(1, 0xffffffffffffffff))); printf(" %ld %ld", pair[0], pair[1]);
		show(__sync_xor_and_fetch_16(pair, W(5, 2))); printf(" %ld %ld", pair[0], pair[1]);
		show(__sync_lock_test_and_set_16(pair, 9)); printf(" %ld %ld", pair[0], pair[1]);
		show(__sync_val_compare_and_swap_16(pair, 9, W(7, 8))); printf(" %ld %ld", pair[0], pair[1]);
		printf(" %d", __sync_bool_compare_and_swap_16(pair, 9, 1)); printf(" %ld %ld", pair[0], pair[1]);
		__sync_lock_release_16(pair); printf(" %ld %ld\n", pair[0], pair[1]);
	}

	/* the pointer is evaluated once; the result is a value of the type */
	mem.s = 10;
	show((u128)__sync_add_and_fetch(signed_object(), 1));
	show((u128)__sync_fetch_and_sub(signed_object(), 20));
	printf(" %d %d %d", signed_calls, (int)sizeof __sync_fetch_and_add(&mem.s, 0), __sync_fetch_and_add(&mem.s, 0) < 0);
	printf(" %d\n", _Generic(__sync_fetch_and_add(&mem.u, 0), u128: 1, i128: 2, default: 3) * 10
		+ _Generic(__sync_fetch_and_add(&mem.s, 0), u128: 1, i128: 2, default: 3));

	printf("guards %d\n", mem.before != W(1, 2) || mem.after != W(3, 4));
	return 0;
}
