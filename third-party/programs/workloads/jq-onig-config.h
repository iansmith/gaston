/* config.h for the Oniguruma 6.9.8 that jq 1.7.1 carries in
   modules/oniguruma: what its configure script finds on Linux/AArch64 with
   musl, written out because the harness runs no configure. Used by both
   builds. jq's own files include no config.h: its configure passes
   everything as -D options, and so does the harness (cmd/progtest/jq.go). */
#define HAVE_ALLOCA 1
#define HAVE_ALLOCA_H 1
#define HAVE_INTTYPES_H 1
#define HAVE_STDINT_H 1
#define HAVE_STDIO_H 1
#define HAVE_STDLIB_H 1
#define HAVE_STRINGS_H 1
#define HAVE_STRING_H 1
#define HAVE_SYS_STAT_H 1
#define HAVE_SYS_TIMES_H 1
#define HAVE_SYS_TIME_H 1
#define HAVE_SYS_TYPES_H 1
#define HAVE_UNISTD_H 1
#define PACKAGE "onig"
#define PACKAGE_NAME "onig"
#define PACKAGE_STRING "onig 6.9.8"
#define PACKAGE_TARNAME "onig"
#define PACKAGE_VERSION "6.9.8"
#define VERSION "6.9.8"
#define SIZEOF_INT 4
#define SIZEOF_LONG 8
#define SIZEOF_LONG_LONG 8
#define SIZEOF_VOIDP 8
#define STDC_HEADERS 1
