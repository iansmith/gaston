/* gaston overlay for musl/arch/aarch64/atomic_arch.h.
 *
 * The original supplies a_ll/a_sc (ldaxr/stlxr) and lets src/internal/atomic.h
 * build its loops from them. The exclusive monitor may be lost between two
 * function calls, so a_ll/a_sc cannot be extern functions; each complete
 * read-modify-write operation is one instead, with a body the linker emits in
 * musl mode (muslprims.go).
 *
 * atomic.h derives the rest in plain C: a_and, a_or, a_inc and a_dec from
 * a_fetch_*, a_store and a_spin from a_barrier, a_or_l from a_or_64, and
 * a_crash, a_ctz_32, a_ctz_l and a_clz_32 without any atomics. */

#define a_cas a_cas
int a_cas(volatile int *p, int t, int s);

#define a_cas_p a_cas_p
void *a_cas_p(volatile void *p, void *t, void *s);

#define a_swap a_swap
int a_swap(volatile int *p, int v);

#define a_fetch_add a_fetch_add
int a_fetch_add(volatile int *p, int v);

#define a_fetch_and a_fetch_and
int a_fetch_and(volatile int *p, int v);

#define a_fetch_or a_fetch_or
int a_fetch_or(volatile int *p, int v);

/* atomic.h would split these into two 32-bit operations. */
#define a_and_64 a_and_64
void a_and_64(volatile uint64_t *p, uint64_t v);

#define a_or_64 a_or_64
void a_or_64(volatile uint64_t *p, uint64_t v);

#define a_barrier a_barrier
void a_barrier(void);

/* Both return 64 for x == 0, like the rbit/clz sequences they replace. */
#define a_ctz_64 a_ctz_64
int a_ctz_64(uint64_t x);

#define a_clz_64 a_clz_64
int a_clz_64(uint64_t x);
