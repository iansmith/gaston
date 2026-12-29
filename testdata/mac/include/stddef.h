/* For the tests of the macOS target until gaston has headers of its own for
 * it (GAST-147): what the test programs take from <stddef.h>. */
#ifndef GASTON_TEST_STDDEF_H
#define GASTON_TEST_STDDEF_H
typedef __SIZE_TYPE__ size_t;
typedef __PTRDIFF_TYPE__ ptrdiff_t;
typedef __WCHAR_TYPE__ wchar_t;
#define NULL ((void *)0)
#define offsetof(type, member) __builtin_offsetof(type, member)
#endif
