/* Values and types of the <limits.h> and <stdint.h> macros. */
#include <limits.h>
#include <stdint.h>
extern int printf(const char *fmt, ...);
#define P(x) printf("%ld %d %d\n", (long)(x), (int)sizeof(x), (x) - (x) - 1 < 0)
#if ULONG_MAX > 0xffffffffUL && LONG_MIN < 0 && UINT_MAX == 4294967295U && INT_MIN < 0
#define OK 1
#else
#define OK 0
#endif
int main(void) {
 P(OK); P(CHAR_MIN); P(CHAR_MAX); P(SCHAR_MIN); P(SCHAR_MAX); P(UCHAR_MAX); P(SHRT_MIN); P(SHRT_MAX); P(USHRT_MAX);
 P(INT_MIN); P(INT_MAX); P(UINT_MAX); P(LONG_MIN); P(LONG_MAX); P(ULONG_MAX); P(LLONG_MIN); P(LLONG_MAX); P(ULLONG_MAX);
 P(INT8_MAX); P(UINT8_MAX); P(INT16_MAX); P(UINT16_MAX); P(INT32_MAX); P(UINT32_MAX); P(INT64_MAX); P(UINT64_MAX); P(SIZE_MAX);
 P(INT32_MIN); P(INT64_MIN);
 return 0; }
