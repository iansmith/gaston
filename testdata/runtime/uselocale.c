/* uselocale returns the locale that was in use, as POSIX has it. The default
   runtime has only the C locale, so that is all there is to see of it. */
#define _POSIX_C_SOURCE 200809L
#include <locale.h>
#include <stdio.h>

int main(void)
{
    locale_t none = (locale_t)0;
    printf("first %d\n", uselocale(none) == LC_GLOBAL_LOCALE);
    locale_t c = newlocale(LC_ALL_MASK, "C", none);
    printf("made %d %d\n", c != none, c != LC_GLOBAL_LOCALE);
    printf("was global %d\n", uselocale(c) == LC_GLOBAL_LOCALE);
    printf("asked %d\n", uselocale(none) == c);
    printf("was c %d\n", uselocale(LC_GLOBAL_LOCALE) == c);
    printf("global %d\n", uselocale(none) == LC_GLOBAL_LOCALE);
    freelocale(c);
    return 0;
}
