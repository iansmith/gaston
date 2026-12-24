// gaston: same-as-gcc; gcc: "e2 84 a6 | f0 9f 98 80 | 61 c3 a9 | 2126 1f600"
/* gcc prints "e2 84 a6 | f0 9f 98 80 | 61 c3 a9 | 2126 1f600", and so does
   gaston since the commit that adds ucn.go. It was: "universal character
   names are not supported" on each of the four lines. C99
   6.4.3: \uXXXX and \UXXXXXXXX in string literals and character constants;
   in a narrow string they are written in UTF-8. */
#include <stdio.h>
static void bytes(const char *s) {
    for (; *s; s++)
        printf("%02x ", (unsigned char)*s);
    printf("| ");
}
int main(void) {
    bytes("\u2126");
    bytes("\U0001F600");
    bytes("a\u00e9");
    printf("%x %x\n", (unsigned)L'\u2126', (unsigned)L"\U0001F600"[0]);
    return 0;
}
