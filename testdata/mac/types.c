/* The types that the target for macOS has differently from the one for Linux
   (GAST-145). gaston checks it for both targets with -fsyntax-only, and so do
   the reference compilers where there is one: gcc on Linux, clang on a Mac.
   It includes no header, because the target for macOS has none yet. */
#ifdef __APPLE__
#define MAC 1
#else
#define MAC 0
#endif
#define SAME(e, T) _Generic((e), T: 1, default: 0)

/* char is signed on macOS and unsigned on Linux for AArch64. */
_Static_assert(((char)-1 < 0) == MAC, "the sign of char");
_Static_assert(('\xff' < 0) == MAC, "the sign of a character constant");
_Static_assert((char)200 == (MAC ? -56 : 200), "the value of a char");
_Static_assert(((char)200 >> 1) == (MAC ? -28 : 100), "a char in arithmetic");
#if MAC != ('\xff' < 0)
#error the sign of a character constant in #if
#endif
#if MAC == defined(__CHAR_UNSIGNED__)
#error __CHAR_UNSIGNED__
#endif

/* wchar_t is int on macOS and unsigned int on Linux. */
_Static_assert(SAME(L'a', int) == MAC, "wchar_t");
_Static_assert(SAME(L'a', unsigned int) == !MAC, "wchar_t");
_Static_assert(SAME(L"a"[0], int) == MAC, "the elements of a wide string");
_Static_assert(SAME((__WCHAR_TYPE__)0, int) == MAC, "__WCHAR_TYPE__");
_Static_assert(SAME((__WINT_TYPE__)0, int) == MAC, "__WINT_TYPE__");
_Static_assert((L'\xffffffff' < 0) == MAC, "the sign of a wide character constant");
_Static_assert(L'\x12345' == 0x12345, "a wide character of more than 8 bits");
_Static_assert(sizeof L"ab" == 12, "the size of a wide string");
#ifdef __WCHAR_MIN__ /* GCC's; clang has only the largest */
_Static_assert((__WCHAR_MIN__ < 0) == MAC, "__WCHAR_MIN__");
#endif
_Static_assert(__WCHAR_MAX__ == (MAC ? 0x7fffffff : 0xffffffffU), "__WCHAR_MAX__");
#if MAC != (L'\xffffffff' < 0)
#error the sign of a wide character constant in #if
#endif
__WCHAR_TYPE__ wide[] = L"wide\x12345";
/* char16_t and char32_t are the same on both. */
_Static_assert(SAME(u'a', unsigned short) && SAME(U'a', unsigned int), "char16_t and char32_t");

/* long double is double on macOS, binary128 or 16 bytes of a double on Linux. */
_Static_assert(sizeof(long double) == (MAC ? 8 : 16), "the size of long double");
_Static_assert(_Alignof(long double) == (MAC ? 8 : 16), "the alignment of long double");
_Static_assert(__SIZEOF_LONG_DOUBLE__ == sizeof(long double), "__SIZEOF_LONG_DOUBLE__");
#if MAC
_Static_assert(__LDBL_MANT_DIG__ == 53 && __LDBL_MAX_EXP__ == 1024, "long double has the values of double");
#endif
_Static_assert(__BIGGEST_ALIGNMENT__ == (MAC ? 8 : 16), "__BIGGEST_ALIGNMENT__");

/* int64_t is long long on macOS and long on Linux; both are 8 bytes. */
_Static_assert(SAME((__INT64_TYPE__)0, long long) == MAC, "__INT64_TYPE__");
_Static_assert(SAME((__UINT64_TYPE__)0, unsigned long long) == MAC, "__UINT64_TYPE__");
#ifdef __INT64_C /* GCC's, and that of a recent clang */
_Static_assert(SAME(__INT64_C(1), long long) == MAC, "__INT64_C");
_Static_assert(SAME(__UINT64_C(1), unsigned long long) == MAC, "__UINT64_C");
#endif
_Static_assert(SAME((__INT_LEAST64_TYPE__)0, long long) == MAC, "__INT_LEAST64_TYPE__");
_Static_assert(SAME((__INT_FAST64_TYPE__)0, long long) == MAC, "__INT_FAST64_TYPE__");
_Static_assert(SAME(__INT64_MAX__, long long) == MAC, "__INT64_MAX__");
_Static_assert(__INT64_MAX__ == 0x7fffffffffffffff && __UINT64_MAX__ == 0xffffffffffffffffu, "the limits");
_Static_assert(sizeof(__INT_FAST16_TYPE__) == (MAC ? 2 : 8), "__INT_FAST16_TYPE__");
_Static_assert(sizeof(__INT_FAST32_TYPE__) == (MAC ? 4 : 8), "__INT_FAST32_TYPE__");
_Static_assert(__INT_FAST16_MAX__ == (MAC ? 0x7fff : 0x7fffffffffffffff), "__INT_FAST16_MAX__");
_Static_assert(__UINT_FAST32_MAX__ == (MAC ? 0xffffffffu : 0xffffffffffffffffu), "__UINT_FAST32_MAX__");

/* A bit-field without a name moves what follows it to a boundary of its type
   on both. By AAPCS64 it aligns its structure as well; on macOS it does not. */
struct zero { char c; int : 0; char d; };
struct gap { char c; long long : 3; char d; };
_Static_assert(__builtin_offsetof(struct zero, d) == 4, "what follows an unnamed bit-field of no width");
_Static_assert(sizeof(struct zero) == (MAC ? 5 : 8), "the size around an unnamed bit-field of no width");
_Static_assert(_Alignof(struct zero) == (MAC ? 1 : 4), "the alignment around an unnamed bit-field of no width");
_Static_assert(sizeof(struct gap) == (MAC ? 3 : 8) && _Alignof(struct gap) == (MAC ? 1 : 8), "an unnamed bit-field");
/* A bit-field of a type that is aligned beyond its size: gcc begins it at the
   next boundary, and clang, whose rule is that of macOS, where it still fits. */
typedef int over __attribute__((aligned(8)));
struct fits { char c; over x : 3; char d; };
_Static_assert(__builtin_offsetof(struct fits, d) == (MAC ? 2 : 9), "a bit-field of an over-aligned type");
_Static_assert(sizeof(struct fits) == (MAC ? 8 : 16) && _Alignof(struct fits) == 8, "a bit-field of an over-aligned type");
struct half { int a; over x : 16; char d; };
struct full { int a; over x : 32; char d; };
_Static_assert(sizeof(struct half) == (MAC ? 16 : 8), "naturally positioned halfword");
_Static_assert(__builtin_offsetof(struct full, d) == (MAC ? 12 : 8), "naturally positioned word");
typedef unsigned int under __attribute__((aligned(1)));
struct halfalign { char c[2]; under x : 16; char d; };
_Static_assert(_Alignof(struct halfalign) == (MAC ? 1 : 2), "a halfword in an under-aligned type");
struct crossing { char c; int x : 20 __attribute__((aligned(2))); char d; };
_Static_assert(__builtin_offsetof(struct crossing, d) == (MAC ? 5 : 7), "fit before field alignment");
/* A bit-field with an alignment of its own beyond the limit of #pragma pack:
   gcc begins it at the limit, and clang at the next bit. */
#pragma pack(push, 1)
struct limited { char c; int x : 3; __attribute__((aligned(16))) int y : 3; char d; };
#pragma pack(pop)
_Static_assert(__builtin_offsetof(struct limited, d) == (MAC ? 2 : 3), "a bit-field's alignment under #pragma pack");
_Static_assert(sizeof(struct limited) == (MAC ? 3 : 4) && _Alignof(struct limited) == 1, "a bit-field's alignment under #pragma pack");

/* What both have. */
_Static_assert(SAME((__SIZE_TYPE__)0, unsigned long), "size_t");
_Static_assert(SAME((__PTRDIFF_TYPE__)0, long), "ptrdiff_t");
_Static_assert(SAME((__INTMAX_TYPE__)0, long), "intmax_t");
_Static_assert(SAME((__INTPTR_TYPE__)0, long), "intptr_t");
_Static_assert(sizeof(long) == 8 && sizeof(void *) == 8 && sizeof(int) == 4, "LP64");
_Static_assert(__BYTE_ORDER__ == __ORDER_LITTLE_ENDIAN__ && __LP64__ && __aarch64__, "the machine");

int main(void) { return wide[0] != L'w'; }
