#define _GNU_SOURCE
#include <locale.h>
#include <stdio.h>
/* The default runtime has only the C locale, and its uselocale changes
   nothing: this prints what both libraries agree on. */
int main(void) {
    locale_t c = newlocale(LC_ALL_MASK, "C", (locale_t)0);
    locale_t d = duplocale(c);
    locale_t old = uselocale(d);
    printf("%d %d %d\n", c != (locale_t)0, d != (locale_t)0, old != (locale_t)0);
    printf("%d\n", uselocale(old) != (locale_t)0);
    freelocale(d);
    freelocale(c);
    return 0;
}
