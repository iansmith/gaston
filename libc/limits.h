/* limits.h — gaston's <limits.h>, both as libc/limits.h and as the built-in header. */
#ifndef GASTON_LIMITS_H
#define GASTON_LIMITS_H

#define CHAR_BIT   8
#define MB_LEN_MAX 16 /* as glibc: at least what any library here needs */
#define SCHAR_MAX  127
#define SCHAR_MIN  (-128)
#define CHAR_MAX   255
#define CHAR_MIN   0
#define UCHAR_MAX  255
#define SHRT_MAX   32767
#define SHRT_MIN   (-32768)
#define USHRT_MAX  65535
#define INT_MAX    2147483647
#define INT_MIN    (-2147483647-1)
#define UINT_MAX   4294967295U
#define LONG_MAX   9223372036854775807L
#define LONG_MIN   (-9223372036854775807L-1)
#define ULONG_MAX  18446744073709551615UL
#define LLONG_MAX  9223372036854775807LL
#define LLONG_MIN  (-9223372036854775807LL-1)
#define ULLONG_MAX 18446744073709551615ULL
#define PATH_MAX   4096

/* C23 */
#if defined __STDC_WANT_IEC_60559_BFP_EXT__ || defined __STDC_VERSION__ && __STDC_VERSION__ > 201710L
#define CHAR_WIDTH   __SCHAR_WIDTH__
#define SCHAR_WIDTH  __SCHAR_WIDTH__
#define UCHAR_WIDTH  __SCHAR_WIDTH__
#define SHRT_WIDTH   __SHRT_WIDTH__
#define USHRT_WIDTH  __SHRT_WIDTH__
#define INT_WIDTH    __INT_WIDTH__
#define UINT_WIDTH   __INT_WIDTH__
#define LONG_WIDTH   __LONG_WIDTH__
#define ULONG_WIDTH  __LONG_WIDTH__
#define LLONG_WIDTH  __LONG_LONG_WIDTH__
#define ULLONG_WIDTH __LONG_LONG_WIDTH__
#endif
#if defined __STDC_VERSION__ && __STDC_VERSION__ > 201710L
#define BOOL_MAX     1
#define BOOL_WIDTH   1
#define __STDC_VERSION_LIMITS_H__ 202311L
#endif

#endif /* GASTON_LIMITS_H */
