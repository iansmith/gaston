/* Operations for lse_mix_main.c, compiled by either compiler: no header and
   no library, only what the compiler makes of the builtins. gcc calls
   libgcc's helpers, by the memory order the program names. */
#define OPS(T, n) \
	T add##n(T *p, T v) { return __atomic_fetch_add(p, v, __ATOMIC_SEQ_CST); } \
	T sub##n(T *p, T v) { return __atomic_sub_fetch(p, v, __ATOMIC_RELAXED); } \
	T and##n(T *p, T v) { return __atomic_fetch_and(p, v, __ATOMIC_ACQUIRE); } \
	T or##n(T *p, T v) { return __atomic_or_fetch(p, v, __ATOMIC_RELEASE); } \
	T xor##n(T *p, T v) { return __atomic_fetch_xor(p, v, __ATOMIC_ACQ_REL); } \
	T nand##n(T *p, T v) { return __atomic_fetch_nand(p, v, __ATOMIC_SEQ_CST); } \
	T swap##n(T *p, T v) { return __atomic_exchange_n(p, v, __ATOMIC_SEQ_CST); } \
	int cas##n(T *p, T *e, T v) { return __atomic_compare_exchange_n(p, e, v, 0, __ATOMIC_SEQ_CST, __ATOMIC_RELAXED); } \
	T sync_add##n(T *p, T v) { return __sync_fetch_and_add(p, v); } \
	T sync_and##n(T *p, T v) { return __sync_and_and_fetch(p, v); } \
	T sync_or##n(T *p, T v) { return __sync_fetch_and_or(p, v); } \
	T sync_xor##n(T *p, T v) { return __sync_xor_and_fetch(p, v); } \
	T sync_cas##n(T *p, T e, T v) { return __sync_val_compare_and_swap(p, e, v); } \
	T sync_set##n(T *p, T v) { return __sync_lock_test_and_set(p, v); }

OPS(signed char, 1)
OPS(short, 2)
OPS(int, 4)
OPS(long, 8)
