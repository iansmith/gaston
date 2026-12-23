/* The layout the arm64 kernel gives a signal frame, with and without
 * _GNU_SOURCE (musl declares mcontext_t differently). */
#include <signal.h>
#include <stddef.h>

_Static_assert(offsetof(ucontext_t, uc_sigmask) == 40, "uc_sigmask");
_Static_assert(offsetof(ucontext_t, uc_mcontext) == 176, "uc_mcontext");
_Static_assert(sizeof(mcontext_t) == 4384, "size of mcontext_t");
_Static_assert(sizeof(ucontext_t) == 4560, "size of ucontext_t");
_Static_assert(_Alignof(ucontext_t) == 16, "alignment of ucontext_t");
#ifdef _GNU_SOURCE
_Static_assert(offsetof(mcontext_t, pc) == 264, "pc");
_Static_assert(offsetof(mcontext_t, __reserved) == 288, "__reserved");
#endif
