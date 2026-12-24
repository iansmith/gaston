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

#endif /* GASTON_LIMITS_H */
