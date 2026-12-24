/* fgetws: a line of characters, decoded as mbrtowc does in the current locale.
 * picolibc's own takes four bytes of the input for one character. */
#include <stdio.h>
#include <wchar.h>

wchar_t *fgetws(wchar_t *s, int size, FILE *stream)
{
    if (size <= 0)
        return NULL;
    mbstate_t state = {0};
    int len = 0;
    while (len < size - 1) {
        int c = getc(stream);
        if (c == EOF)
            break;
        char byte = (char)c;
        wchar_t wide;
        size_t used = mbrtowc(&wide, &byte, 1, &state);
        if (used == (size_t)-2)
            continue; /* a character of several bytes */
        if (used == (size_t)-1)
            return NULL; /* mbrtowc set errno to EILSEQ */
        s[len++] = wide;
        if (wide == L'\n')
            break;
    }
    if (len == 0 || ferror(stream))
        return NULL;
    s[len] = L'\0';
    return s;
}
