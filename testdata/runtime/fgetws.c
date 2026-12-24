/* fgetws reads a line of wide characters, one for each character of the
   input, and gives a last line without a newline. */
#include <stdio.h>
#include <wchar.h>

static void show(const wchar_t *got, const wchar_t *buf, FILE *f)
{
    if (!got) {
        printf("null");
    } else {
        printf("%d [", (int)wcslen(buf));
        for (; *buf; buf++)
            putchar(*buf == L'\n' ? '/' : (int)*buf);
        printf("]");
    }
    printf(" eof %d err %d\n", feof(f) != 0, ferror(f) != 0);
}

static void lines(const char *text, int size)
{
    wchar_t buf[16];
    FILE *f = fopen("t", "w");
    fputs(text, f);
    fclose(f);
    /* A stream of its own: the one written is a stream of bytes. */
    f = fopen("t", "r");
    wchar_t *got;
    int n = 0;
    do {
        got = fgetws(buf, size, f);
        show(got, buf, f);
    } while (got && ++n < 8);
    fclose(f);
}

int main(void)
{
    lines("abcd\n\nlast", 16);
    lines("a\n", 16);
    lines("", 16);
    lines("abcdefg", 4);

    wchar_t buf[16];
    for (int i = 0; i < 3; i++)
        show(fgetws(buf, 16, stdin), buf, stdin);
    return 0;
}
