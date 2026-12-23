/* stddef.h — gaston common type definitions */
#ifndef GASTON_STDDEF_H
#define GASTON_STDDEF_H

typedef unsigned long size_t;
typedef long            ptrdiff_t;
typedef long            intptr_t;
typedef unsigned int    wchar_t;
#define NULL 0
#define offsetof(type, member) __builtin_offsetof(type, member)

#endif /* GASTON_STDDEF_H */

/* As with GCC's <stddef.h>, only a header that asks for wint_t gets it. */
#ifdef __need_wint_t
#undef __need_wint_t
#ifndef _WINT_T
#define _WINT_T
typedef unsigned int wint_t;
#endif
#endif
