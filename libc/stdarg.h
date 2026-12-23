/* stdarg.h — gaston variadic argument support */
#ifndef GASTON_STDARG_H
#define GASTON_STDARG_H

/* The compiler defines va_list as the AAPCS64 structure; va_arg(ap, T) is a
   compiler built-in keyword and needs no macro. */
typedef __builtin_va_list va_list;
typedef __builtin_va_list __gnuc_va_list; /* GCC's name, which C libraries use */
#define va_start(ap, last)  __builtin_va_start(ap, last)
#define va_end(ap)          __builtin_va_end(ap)
#define va_copy(dst, src)   __builtin_va_copy(dst, src)

#endif /* GASTON_STDARG_H */
