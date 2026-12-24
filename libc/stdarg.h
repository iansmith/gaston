/* stdarg.h — gaston variadic argument support */
#ifndef GASTON_STDARG_H
#define GASTON_STDARG_H

/* The compiler defines va_list as the AAPCS64 structure. va_arg(ap, T) is a
   compiler built-in keyword; C11 wants a macro of that name too. */
typedef __builtin_va_list va_list;
typedef __builtin_va_list __gnuc_va_list; /* GCC's name, which C libraries use */
#if defined __STDC_VERSION__ && __STDC_VERSION__ > 201710L
#define va_start(ap, ...)   __builtin_va_start(ap, 0)
#define __STDC_VERSION_STDARG_H__ 202311L
#else
#define va_start(ap, last)  __builtin_va_start(ap, last)
#endif
#define va_end(ap)          __builtin_va_end(ap)
#define va_copy(dst, src)   __builtin_va_copy(dst, src)
#define va_arg(ap, type)    va_arg(ap, type)

#endif /* GASTON_STDARG_H */
