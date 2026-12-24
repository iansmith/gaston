/* <stdatomic.h> of gaston, on the __atomic_ builtins (atomics.go). It is
   the compiler's header: built in, and on the include path of a program
   compiled for musl, which has none.

   The functions are atomic for objects of 1, 2, 4 and 8 bytes of any type;
   larger ones are a compile error. */
#ifndef _STDATOMIC_H
#define _STDATOMIC_H

typedef enum memory_order {
    memory_order_relaxed = __ATOMIC_RELAXED,
    memory_order_consume = __ATOMIC_CONSUME,
    memory_order_acquire = __ATOMIC_ACQUIRE,
    memory_order_release = __ATOMIC_RELEASE,
    memory_order_acq_rel = __ATOMIC_ACQ_REL,
    memory_order_seq_cst = __ATOMIC_SEQ_CST
} memory_order;

typedef _Atomic _Bool              atomic_bool;
typedef _Atomic char               atomic_char;
typedef _Atomic signed char        atomic_schar;
typedef _Atomic unsigned char      atomic_uchar;
typedef _Atomic short              atomic_short;
typedef _Atomic unsigned short     atomic_ushort;
typedef _Atomic int                atomic_int;
typedef _Atomic unsigned int       atomic_uint;
typedef _Atomic long               atomic_long;
typedef _Atomic unsigned long      atomic_ulong;
typedef _Atomic long long          atomic_llong;
typedef _Atomic unsigned long long atomic_ullong;
typedef _Atomic __CHAR16_TYPE__    atomic_char16_t;
typedef _Atomic __CHAR32_TYPE__    atomic_char32_t;
typedef _Atomic __WCHAR_TYPE__     atomic_wchar_t;
typedef _Atomic __INT_LEAST8_TYPE__   atomic_int_least8_t;
typedef _Atomic __UINT_LEAST8_TYPE__  atomic_uint_least8_t;
typedef _Atomic __INT_LEAST16_TYPE__  atomic_int_least16_t;
typedef _Atomic __UINT_LEAST16_TYPE__ atomic_uint_least16_t;
typedef _Atomic __INT_LEAST32_TYPE__  atomic_int_least32_t;
typedef _Atomic __UINT_LEAST32_TYPE__ atomic_uint_least32_t;
typedef _Atomic __INT_LEAST64_TYPE__  atomic_int_least64_t;
typedef _Atomic __UINT_LEAST64_TYPE__ atomic_uint_least64_t;
typedef _Atomic __INT_FAST8_TYPE__    atomic_int_fast8_t;
typedef _Atomic __UINT_FAST8_TYPE__   atomic_uint_fast8_t;
typedef _Atomic __INT_FAST16_TYPE__   atomic_int_fast16_t;
typedef _Atomic __UINT_FAST16_TYPE__  atomic_uint_fast16_t;
typedef _Atomic __INT_FAST32_TYPE__   atomic_int_fast32_t;
typedef _Atomic __UINT_FAST32_TYPE__  atomic_uint_fast32_t;
typedef _Atomic __INT_FAST64_TYPE__   atomic_int_fast64_t;
typedef _Atomic __UINT_FAST64_TYPE__  atomic_uint_fast64_t;
typedef _Atomic __INTPTR_TYPE__    atomic_intptr_t;
typedef _Atomic __UINTPTR_TYPE__   atomic_uintptr_t;
typedef _Atomic __SIZE_TYPE__      atomic_size_t;
typedef _Atomic __PTRDIFF_TYPE__   atomic_ptrdiff_t;
typedef _Atomic __INTMAX_TYPE__    atomic_intmax_t;
typedef _Atomic __UINTMAX_TYPE__   atomic_uintmax_t;

#define ATOMIC_BOOL_LOCK_FREE     __GCC_ATOMIC_BOOL_LOCK_FREE
#define ATOMIC_CHAR_LOCK_FREE     __GCC_ATOMIC_CHAR_LOCK_FREE
#define ATOMIC_CHAR16_T_LOCK_FREE __GCC_ATOMIC_CHAR16_T_LOCK_FREE
#define ATOMIC_CHAR32_T_LOCK_FREE __GCC_ATOMIC_CHAR32_T_LOCK_FREE
#define ATOMIC_WCHAR_T_LOCK_FREE  __GCC_ATOMIC_WCHAR_T_LOCK_FREE
#define ATOMIC_SHORT_LOCK_FREE    __GCC_ATOMIC_SHORT_LOCK_FREE
#define ATOMIC_INT_LOCK_FREE      __GCC_ATOMIC_INT_LOCK_FREE
#define ATOMIC_LONG_LOCK_FREE     __GCC_ATOMIC_LONG_LOCK_FREE
#define ATOMIC_LLONG_LOCK_FREE    __GCC_ATOMIC_LLONG_LOCK_FREE
#define ATOMIC_POINTER_LOCK_FREE  __GCC_ATOMIC_POINTER_LOCK_FREE

#if defined __STDC_VERSION__ && __STDC_VERSION__ > 201710L
typedef _Atomic __CHAR8_TYPE__     atomic_char8_t;
#define ATOMIC_CHAR8_T_LOCK_FREE  __GCC_ATOMIC_CHAR8_T_LOCK_FREE
#define __STDC_VERSION_STDATOMIC_H__ 202311L
#else
#define ATOMIC_VAR_INIT(value) (value)
#endif
#define kill_dependency(y) (y)
#define atomic_is_lock_free(obj) __atomic_is_lock_free(sizeof(*(obj)), (obj))

/* Values go through an object of the type that obj points to, so that every
   type of a supported size is handled, not only the integers and pointers.
   That object is not atomic: the comma makes the operand of __typeof__ a
   value, which has no qualifiers (gcc's header does the same). */
#define atomic_store_explicit(obj, val, mo) \
    ({ __typeof__((void)0, *(obj)) __atomic_v = (val); __atomic_store((obj), &__atomic_v, (mo)); })
#define atomic_store(obj, val) atomic_store_explicit(obj, val, __ATOMIC_SEQ_CST)
#define atomic_init(obj, val)  atomic_store_explicit(obj, val, __ATOMIC_RELAXED)

#define atomic_load_explicit(obj, mo) \
    ({ __typeof__((void)0, *(obj)) __atomic_r; __atomic_load((obj), &__atomic_r, (mo)); __atomic_r; })
#define atomic_load(obj) atomic_load_explicit(obj, __ATOMIC_SEQ_CST)

#define atomic_exchange_explicit(obj, val, mo) \
    ({ __typeof__((void)0, *(obj)) __atomic_v = (val), __atomic_r; \
       __atomic_exchange((obj), &__atomic_v, &__atomic_r, (mo)); __atomic_r; })
#define atomic_exchange(obj, val) atomic_exchange_explicit(obj, val, __ATOMIC_SEQ_CST)

#define atomic_compare_exchange_strong_explicit(obj, exp, des, suc, fail) \
    ({ __typeof__((void)0, *(obj)) __atomic_v = (des); \
       __atomic_compare_exchange((obj), (exp), &__atomic_v, 0, (suc), (fail)); })
#define atomic_compare_exchange_strong(obj, exp, des) \
    atomic_compare_exchange_strong_explicit(obj, exp, des, __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST)
#define atomic_compare_exchange_weak_explicit(obj, exp, des, suc, fail) \
    ({ __typeof__((void)0, *(obj)) __atomic_v = (des); \
       __atomic_compare_exchange((obj), (exp), &__atomic_v, 1, (suc), (fail)); })
#define atomic_compare_exchange_weak(obj, exp, des) \
    atomic_compare_exchange_weak_explicit(obj, exp, des, __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST)

#define atomic_fetch_add_explicit(obj, val, mo) __atomic_fetch_add((obj), (val), (mo))
#define atomic_fetch_sub_explicit(obj, val, mo) __atomic_fetch_sub((obj), (val), (mo))
#define atomic_fetch_or_explicit(obj, val, mo)  __atomic_fetch_or((obj), (val), (mo))
#define atomic_fetch_xor_explicit(obj, val, mo) __atomic_fetch_xor((obj), (val), (mo))
#define atomic_fetch_and_explicit(obj, val, mo) __atomic_fetch_and((obj), (val), (mo))
#define atomic_fetch_add(obj, val) __atomic_fetch_add((obj), (val), __ATOMIC_SEQ_CST)
#define atomic_fetch_sub(obj, val) __atomic_fetch_sub((obj), (val), __ATOMIC_SEQ_CST)
#define atomic_fetch_or(obj, val)  __atomic_fetch_or((obj), (val), __ATOMIC_SEQ_CST)
#define atomic_fetch_xor(obj, val) __atomic_fetch_xor((obj), (val), __ATOMIC_SEQ_CST)
#define atomic_fetch_and(obj, val) __atomic_fetch_and((obj), (val), __ATOMIC_SEQ_CST)

/* The six operations that C11 makes functions are declared as in gcc's
   header, so that a program can name one without calling it (a call is the
   macro). Their definitions are libatomic's, which gaston does not provide:
   a program that uses the address of one does not link. */
extern void atomic_thread_fence(memory_order);
#define atomic_thread_fence(mo) __atomic_thread_fence(mo)
extern void atomic_signal_fence(memory_order);
#define atomic_signal_fence(mo) __atomic_signal_fence(mo)

typedef _Atomic struct { _Bool __val; } atomic_flag;
#define ATOMIC_FLAG_INIT { 0 }
extern _Bool atomic_flag_test_and_set(volatile atomic_flag *);
extern _Bool atomic_flag_test_and_set_explicit(volatile atomic_flag *, memory_order);
extern void atomic_flag_clear(volatile atomic_flag *);
extern void atomic_flag_clear_explicit(volatile atomic_flag *, memory_order);
#define atomic_flag_test_and_set_explicit(obj, mo) __atomic_test_and_set((obj), (mo))
#define atomic_flag_test_and_set(obj)              __atomic_test_and_set((obj), __ATOMIC_SEQ_CST)
#define atomic_flag_clear_explicit(obj, mo)        __atomic_clear((obj), (mo))
#define atomic_flag_clear(obj)                     __atomic_clear((obj), __ATOMIC_SEQ_CST)

#endif /* _STDATOMIC_H */
