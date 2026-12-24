#include <assert.h>
#include <float.h>
#include <limits.h>
#include <math.h>
#include <stdalign.h>
#include <stdatomic.h>
#include <stddef.h>
#include <stdint.h>
#include <stdio.h>

static_assert(BOOL_WIDTH == 1 && BOOL_MAX == 1);
static_assert(CHAR_WIDTH == CHAR_BIT && INT_WIDTH == 32 && ULLONG_WIDTH == 64);

alignas(16) atomic_char8_t c8 = 200;
static const float inf = INFINITY, not_a = NAN;
constexpr double largest = DBL_NORM_MAX;

static void put(const unsigned char *s) {
    for (; *s; s++) printf("%d ", *s);
    printf("\n");
}

int main(void) {
    printf("%d %d %d %d %d\n", SHRT_WIDTH, USHRT_WIDTH, LONG_WIDTH, ULONG_WIDTH, LLONG_WIDTH);
    printf("%d %d %d %d %d\n", INT8_WIDTH, UINT_LEAST16_WIDTH, INT_FAST16_WIDTH, SIZE_WIDTH, WCHAR_WIDTH);
    printf("%d %d %d\n", inf > FLT_MAX, not_a != not_a, FLT_NORM_MAX == FLT_MAX);
    printf("%d %d\n", largest == DBL_MAX, LDBL_NORM_MAX == LDBL_MAX);
    printf("%d %d %d\n", isnan(FLT_SNAN) != 0, isnan(DBL_SNAN) != 0, FLT_IS_IEC_60559 + DBL_IS_IEC_60559 > 0);
    printf("%d %d %d\n", (int)alignof(max_align_t) >= 8, c8 + 1, ATOMIC_CHAR8_T_LOCK_FREE);
    put(u8"a\u00e9\xff");
    printf("%d %d\n", u8"\xff"[0] > 0, u8'\xfe');
    return 0;
}
