/* For the quickjs-stub-atomics entry: both compilers read this in place of
 * <stdatomic.h>.  Nothing here is atomic; the workload has one thread. */
#define _Atomic(T) T
#define atomic_load(p) (*(p))
#define atomic_store(p, v) (*(p) = (v))
#define atomic_exchange(p, v) ({ __typeof__(*(p)) o_ = *(p); *(p) = (v); o_; })
#define atomic_fetch_add(p, v) ({ __typeof__(*(p)) o_ = *(p); *(p) = o_ + (v); o_; })
#define atomic_fetch_sub(p, v) ({ __typeof__(*(p)) o_ = *(p); *(p) = o_ - (v); o_; })
#define atomic_fetch_and(p, v) ({ __typeof__(*(p)) o_ = *(p); *(p) = o_ & (v); o_; })
#define atomic_fetch_or(p, v) ({ __typeof__(*(p)) o_ = *(p); *(p) = o_ | (v); o_; })
#define atomic_fetch_xor(p, v) ({ __typeof__(*(p)) o_ = *(p); *(p) = o_ ^ (v); o_; })
#define atomic_compare_exchange_strong(p, e, d) \
	({ int ok_ = *(p) == *(e); if (ok_) *(p) = (d); else *(e) = *(p); ok_; })
