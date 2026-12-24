/* stddef.h — gaston's <stddef.h>, both as libc/stddef.h and as the built-in header. */
#ifndef GASTON_STDDEF_H
#define GASTON_STDDEF_H

typedef unsigned long size_t;
typedef long            ptrdiff_t;
typedef unsigned int    wchar_t;
#define NULL 0
#define offsetof(type, member) __builtin_offsetof(type, member)
typedef struct { long long __ll; long double __ld; } max_align_t;

#if defined __STDC_VERSION__ && __STDC_VERSION__ > 201710L
typedef __typeof__(nullptr) nullptr_t;
#define unreachable() (__builtin_unreachable())
#define __STDC_VERSION_STDDEF_H__ 202311L
#endif

#endif /* GASTON_STDDEF_H */

/* As with GCC's <stddef.h>, only a header that asks for wint_t gets it. */
#ifdef __need_wint_t
#undef __need_wint_t
#ifndef _WINT_T
#define _WINT_T
typedef unsigned int wint_t;
#endif
#endif
