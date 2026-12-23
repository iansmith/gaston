#include <stdio.h>

/* Escape sequences that C does not define: GCC takes \e and \E for the escape
   character and any other character for itself, with a warning. */
static const char narrow[] = "\e\E\X41\(\{\[\%\i\q\8\\\x41\101";
static const unsigned wide[] = L"\e\i\q\x3b1";

int main(void) {
    for (int i = 0; i < (int)sizeof narrow; i++)
        printf("%d ", narrow[i]);
    printf("\n");
    for (int i = 0; i < (int)(sizeof wide / sizeof *wide); i++)
        printf("%d ", wide[i]);
    printf("\n");
    printf("%d %d %d %d %d\n", '\e', '\X', '\i', '\%', '\x41');
    printf("\d %s\n", "\w+\s*");
#if '\e' == 27 && '\i' == 'i' && '\%' == '%'
    printf("same in #if\n");
#endif
    return 0;
}
