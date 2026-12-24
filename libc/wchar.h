/* wchar.h — gaston's <wchar.h>, both as libc/wchar.h and as the built-in
 * header. The types are those libgastonc.a was compiled with. It declares the
 * functions that the archive has: of the wide streams only fgetws. */
#ifndef _WCHAR_H
#define _WCHAR_H

typedef unsigned long size_t;
typedef unsigned int wchar_t;
#ifndef _WINT_T
#define _WINT_T
typedef unsigned int wint_t;
#endif
typedef struct {
    int __count;
    union {
        wint_t __wch;
        unsigned char __wchb[4];
    } __value;
} mbstate_t;
struct tm;
typedef struct _IO_FILE FILE;

#define NULL 0
#define WEOF ((wint_t)-1)
#define WCHAR_MIN 0U
#define WCHAR_MAX 4294967295U

wint_t btowc(int c);
int    wctob(wint_t c);
int    mbsinit(const mbstate_t *ps);
size_t mbrlen(const char *s, size_t n, mbstate_t *ps);
size_t mbrtowc(wchar_t *pwc, const char *s, size_t n, mbstate_t *ps);
size_t wcrtomb(char *s, wchar_t wc, mbstate_t *ps);
size_t mbsrtowcs(wchar_t *dst, const char **src, size_t len, mbstate_t *ps);
size_t wcsrtombs(char *dst, const wchar_t **src, size_t len, mbstate_t *ps);
wchar_t *fgetws(wchar_t *s, int size, FILE *stream);

double             wcstod(const wchar_t *s, wchar_t **end);
float              wcstof(const wchar_t *s, wchar_t **end);
long               wcstol(const wchar_t *s, wchar_t **end, int base);
long long          wcstoll(const wchar_t *s, wchar_t **end, int base);
unsigned long      wcstoul(const wchar_t *s, wchar_t **end, int base);
unsigned long long wcstoull(const wchar_t *s, wchar_t **end, int base);

wchar_t *wcscpy(wchar_t *dst, const wchar_t *src);
wchar_t *wcsncpy(wchar_t *dst, const wchar_t *src, size_t n);
wchar_t *wcscat(wchar_t *dst, const wchar_t *src);
wchar_t *wcsncat(wchar_t *dst, const wchar_t *src, size_t n);
int      wcscmp(const wchar_t *a, const wchar_t *b);
int      wcscoll(const wchar_t *a, const wchar_t *b);
int      wcsncmp(const wchar_t *a, const wchar_t *b, size_t n);
size_t   wcsxfrm(wchar_t *dst, const wchar_t *src, size_t n);
wchar_t *wcschr(const wchar_t *s, wchar_t c);
size_t   wcscspn(const wchar_t *s, const wchar_t *reject);
wchar_t *wcspbrk(const wchar_t *s, const wchar_t *accept);
wchar_t *wcsrchr(const wchar_t *s, wchar_t c);
size_t   wcsspn(const wchar_t *s, const wchar_t *accept);
wchar_t *wcsstr(const wchar_t *s, const wchar_t *find);
wchar_t *wcstok(wchar_t *s, const wchar_t *delim, wchar_t **save);
size_t   wcslen(const wchar_t *s);
int      wmemcmp(const wchar_t *a, const wchar_t *b, size_t n);
wchar_t *wmemchr(const wchar_t *s, wchar_t c, size_t n);
wchar_t *wmemcpy(wchar_t *dst, const wchar_t *src, size_t n);
wchar_t *wmemmove(wchar_t *dst, const wchar_t *src, size_t n);
wchar_t *wmemset(wchar_t *s, wchar_t c, size_t n);
size_t   wcsftime(wchar_t *s, size_t max, const wchar_t *fmt, const struct tm *tm);

/* POSIX, XSI, BSD and GNU functions, each when picolibc's <wchar.h> declares
 * it: with no macro that asks for less, or with the one that asks for it. */
#if defined(_GNU_SOURCE) || defined(_DEFAULT_SOURCE) || defined(_BSD_SOURCE) || defined(_SVID_SOURCE) || \
    (!defined(__STRICT_ANSI__) && !defined(_ANSI_SOURCE) && !defined(_ISOC99_SOURCE) && \
     !defined(_POSIX_SOURCE) && !defined(_POSIX_C_SOURCE) && !defined(_XOPEN_SOURCE))
#define _GASTON_WCHAR_DEFAULT 1
#endif

#if defined(_GASTON_WCHAR_DEFAULT) || (_POSIX_C_SOURCE - 0) >= 200809L || (_XOPEN_SOURCE - 0) >= 700
typedef struct __locale_t *locale_t;
size_t   mbsnrtowcs(wchar_t *dst, const char **src, size_t nms, size_t len, mbstate_t *ps);
size_t   wcsnrtombs(char *dst, const wchar_t **src, size_t nwc, size_t len, mbstate_t *ps);
wchar_t *wcpcpy(wchar_t *dst, const wchar_t *src);
wchar_t *wcpncpy(wchar_t *dst, const wchar_t *src, size_t n);
wchar_t *wcsdup(const wchar_t *s);
size_t   wcsnlen(const wchar_t *s, size_t n);
int      wcscasecmp(const wchar_t *a, const wchar_t *b);
int      wcsncasecmp(const wchar_t *a, const wchar_t *b, size_t n);
int      wcscasecmp_l(const wchar_t *a, const wchar_t *b, locale_t loc);
int      wcsncasecmp_l(const wchar_t *a, const wchar_t *b, size_t n, locale_t loc);
int      wcscoll_l(const wchar_t *a, const wchar_t *b, locale_t loc);
size_t   wcsxfrm_l(wchar_t *dst, const wchar_t *src, size_t n, locale_t loc);
#endif

#if defined(_GNU_SOURCE) || defined(_XOPEN_SOURCE)
int wcwidth(const wchar_t c);
int wcswidth(const wchar_t *s, size_t n);
#endif

#ifdef _GASTON_WCHAR_DEFAULT
size_t wcslcat(wchar_t *dst, const wchar_t *src, size_t size);
size_t wcslcpy(wchar_t *dst, const wchar_t *src, size_t size);
#endif

#ifdef _GNU_SOURCE
wchar_t           *wmempcpy(wchar_t *dst, const wchar_t *src, size_t n);
size_t             wcsftime_l(wchar_t *s, size_t max, const wchar_t *fmt, const struct tm *tm, locale_t loc);
double             wcstod_l(const wchar_t *s, wchar_t **end, locale_t loc);
float              wcstof_l(const wchar_t *s, wchar_t **end, locale_t loc);
long               wcstol_l(const wchar_t *s, wchar_t **end, int base, locale_t loc);
long long          wcstoll_l(const wchar_t *s, wchar_t **end, int base, locale_t loc);
unsigned long      wcstoul_l(const wchar_t *s, wchar_t **end, int base, locale_t loc);
unsigned long long wcstoull_l(const wchar_t *s, wchar_t **end, int base, locale_t loc);
#endif

#endif /* _WCHAR_H */
