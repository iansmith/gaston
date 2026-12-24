#define _GNU_SOURCE
#include <ctype.h>
#include <locale.h>
#include <stdio.h>
int main(void) {
    locale_t c = newlocale(LC_ALL_MASK, "C", (locale_t)0);
    int chars[] = {'a', 'Z', '7', ' ', '\t', '!', 1};
    for (int i = 0; i < 7; i++) {
        int x = chars[i];
        printf("%d%d%d%d%d%d%d%d%d%d%d%d %d %d %d %d\n", !!isalnum_l(x, c), !!isalpha_l(x, c), !!isblank_l(x, c),
               !!iscntrl_l(x, c), !!isdigit_l(x, c), !!isgraph_l(x, c), !!islower_l(x, c), !!isprint_l(x, c),
               !!ispunct_l(x, c), !!isspace_l(x, c), !!isupper_l(x, c), !!isxdigit_l(x, c),
               tolower_l(x, c), toupper_l(x, c), !!isascii(x), toascii(x + 128));
    }
    freelocale(c);
    return 0;
}
