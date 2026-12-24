/* wctype.h — gaston's <wctype.h>, both as libc/wctype.h and as the built-in
 * header. The types are those libgastonc.a was compiled with. */
#ifndef _WCTYPE_H
#define _WCTYPE_H

#ifndef _WINT_T
#define _WINT_T
typedef unsigned int wint_t;
#endif
typedef unsigned short wctype_t;
typedef int wctrans_t;

#define WEOF ((wint_t)-1)

int iswalnum(wint_t c);
int iswalpha(wint_t c);
int iswblank(wint_t c);
int iswcntrl(wint_t c);
int iswdigit(wint_t c);
int iswgraph(wint_t c);
int iswlower(wint_t c);
int iswprint(wint_t c);
int iswpunct(wint_t c);
int iswspace(wint_t c);
int iswupper(wint_t c);
int iswxdigit(wint_t c);
wctype_t wctype(const char *property);
int iswctype(wint_t c, wctype_t desc);
wint_t towlower(wint_t c);
wint_t towupper(wint_t c);
wctrans_t wctrans(const char *property);
wint_t towctrans(wint_t c, wctrans_t desc);

#ifndef _GASTON_FEATURES
#define _GASTON_FEATURES 1
#if !defined(_GNU_SOURCE) && !defined(_BSD_SOURCE) && !defined(_DEFAULT_SOURCE) && !defined(_XOPEN_SOURCE) && \
    !defined(_POSIX_SOURCE) && !defined(_POSIX_C_SOURCE) && !defined(__STRICT_ANSI__)
#define _GASTON_BARE 1
#endif
#if defined(_GNU_SOURCE) || defined(_BSD_SOURCE) || defined(_DEFAULT_SOURCE) || defined(_GASTON_BARE)
#define _GASTON_BSD 1
#endif
#if defined(_GASTON_BSD) || defined(_XOPEN_SOURCE)
#define _GASTON_XOPEN 1
#endif
#if defined(_GASTON_XOPEN) || defined(_POSIX_SOURCE) || defined(_POSIX_C_SOURCE)
#define _GASTON_POSIX 1
#endif
#endif
#ifdef _GASTON_POSIX
typedef struct __locale_t *locale_t;
int iswalnum_l(wint_t c, locale_t loc);
int iswalpha_l(wint_t c, locale_t loc);
int iswblank_l(wint_t c, locale_t loc);
int iswcntrl_l(wint_t c, locale_t loc);
int iswdigit_l(wint_t c, locale_t loc);
int iswgraph_l(wint_t c, locale_t loc);
int iswlower_l(wint_t c, locale_t loc);
int iswprint_l(wint_t c, locale_t loc);
int iswpunct_l(wint_t c, locale_t loc);
int iswspace_l(wint_t c, locale_t loc);
int iswupper_l(wint_t c, locale_t loc);
int iswxdigit_l(wint_t c, locale_t loc);
int iswctype_l(wint_t c, wctype_t desc, locale_t loc);
wint_t towlower_l(wint_t c, locale_t loc);
wint_t towupper_l(wint_t c, locale_t loc);
wint_t towctrans_l(wint_t c, wctrans_t desc, locale_t loc);
wctrans_t wctrans_l(const char *property, locale_t loc);
wctype_t wctype_l(const char *property, locale_t loc);
#endif
#endif /* _WCTYPE_H */
