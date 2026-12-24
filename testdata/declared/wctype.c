#define _GNU_SOURCE
#include <locale.h>
#include <wctype.h>
#include <stdio.h>
int main(void) {
    locale_t l = newlocale(LC_ALL_MASK, "C", (locale_t)0);
    wint_t chars[] = {'a', 'Z', '7', ' ', '\t', '!', 1};
    for (int i = 0; i < 7; i++) {
        wint_t x = chars[i];
        printf("%d%d%d%d%d%d%d%d%d%d%d%d ", !!iswalnum_l(x, l), !!iswalpha_l(x, l), !!iswblank_l(x, l),
               !!iswcntrl_l(x, l), !!iswdigit_l(x, l), !!iswgraph_l(x, l), !!iswlower_l(x, l), !!iswprint_l(x, l),
               !!iswpunct_l(x, l), !!iswspace_l(x, l), !!iswupper_l(x, l), !!iswxdigit_l(x, l));
        printf("%d %d %d %d\n", (int)towlower_l(x, l), (int)towupper_l(x, l), !!iswctype_l(x, wctype_l("digit", l), l),
               (int)towctrans_l(x, wctrans_l("toupper", l), l));
    }
    return 0;
}
