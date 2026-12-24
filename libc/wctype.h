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

#endif /* _WCTYPE_H */
